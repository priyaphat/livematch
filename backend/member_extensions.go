package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const memberExtensionsSchema = `
alter table matches add column if not exists finished_on text not null default '';
alter table members add column if not exists private_info text not null default '';
alter table members add column if not exists venue_used boolean not null default false;
create table if not exists member_rank_settings(admin_id text primary key references admin_users(id) on delete cascade, config jsonb not null, evaluated_at timestamptz);
alter table members add column if not exists rank_vip boolean not null default false;
alter table member_rank_settings add column if not exists last_run_at timestamptz;
alter table member_rank_settings add column if not exists manual_at timestamptz;
create table if not exists member_ranks(admin_id text not null references admin_users(id) on delete cascade, member_id text primary key references members(id) on delete cascade,points numeric(18,4) not null, tier text not null);
create or replace function remember_member_visit() returns trigger language plpgsql as $$
begin
 if new.member_id is not null then
 update members set venue_used=true where id=new.member_id and not venue_used;
 end if;
 return new;
end $$;
do $$ declare tbl text; begin
 foreach tbl in array array['players','bookings','booking_payments','billing_accounts','player_payment_events'] loop
 execute format('create or replace trigger remember_member_visit after insert or update of member_id on %I for each row execute function remember_member_visit()',tbl);
 end loop;
end $$;
create index if not exists members_cleanup_age on members(admin_id,created_at) where deleted_at is null and not venue_used;
`

func (a *app) changeFilteredTypes(w http.ResponseWriter, r *http.Request, admin string) {
	var b struct {
		Search, MemberType, Target string
		Total                      int
	}
	ctx := r.Context()
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b) != nil || b.Total < 1 || b.Target == "" {
		http.Error(w, "ข้อมูลไม่ครบ", 400)
		return
	}
	mt, e := a.memberTypeForWrite(ctx, admin, b.Target)
	if e != nil {
		http.Error(w, "ประเภทไม่ถูกต้อง", 400)
		return
	}
	tx, e := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		http.Error(w, "ไม่สามารถเริ่มบันทึก", 500)
		return
	}
	defer tx.Rollback()
	search := strings.TrimSpace(b.Search)
	digits := phoneSearchDigits(search)
	var total, changed int
	e = tx.QueryRowContext(ctx, `with chosen as materialized (select m.id from members m left join member_types mt on mt.id=m.member_type_id
 where m.admin_id=$1 and m.deleted_at is null and ($6='' or m.member_type_id=$6 or mt.code=$6)
 and ($2='' or lower(m.name) like $3 or lower(coalesce(nullif(m.contact_email,''),(select email from public_users where id=m.public_user_id))) like $3 or ($4<>'' and (m.phone like $5 or replace(m.phone,'+66','0') like $5)))),
 updated as (update members set member_type_id=$7,member_type=case when $8='club' then 'club' else 'general' end,updated_at=now()
 where admin_id=$1 and id in (select id from chosen) and member_type_id is distinct from $7 returning id)
 select (select count(*) from chosen),count(*) from updated`, admin, search, "%"+strings.ToLower(search)+"%", digits, "%"+digits+"%", strings.TrimSpace(b.MemberType), mt.ID, mt.Code).Scan(&total, &changed)
	if e != nil || total != b.Total {
		writeJSON(w, 409, map[string]string{"error": "รายชื่อเปลี่ยนแปลง กรุณาโหลดใหม่"})
		return
	}
	if a.insertActivityLogTx(ctx, tx, "admin", admin, "bulk_update_member_types", "member", "", map[string]any{"submitted": total, "changed": changed, "target": mt.ID}) != nil || tx.Commit() != nil {
		http.Error(w, "บันทึกไม่สำเร็จ", 500)
		return
	}
	writeJSON(w, 200, map[string]int{"changed": changed})
}

type personalInfo struct {
	First    string `json:"first"`
	Last     string `json:"last"`
	Address  string `json:"address"`
	National string `json:"national"`
}

func (a *app) privateMember(w http.ResponseWriter, r *http.Request, admin, id string) {
	w.Header().Set("Cache-Control", "no-store")
	var data personalInfo
	var raw string
	ctx := r.Context()
	if a.db.QueryRowContext(ctx, "select private_info from members where admin_id=$1 and id=$2 and deleted_at is null", admin, id).Scan(&raw) != nil {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case "GET":
		if raw != "" {
			v, e := decryptSecret(raw)
			if e != nil || json.Unmarshal([]byte(v), &data) != nil {
				http.Error(w, "อ่านข้อมูลไม่ได้", 500)
				return
			}
		}
	case "PUT":
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&data) != nil || len([]rune(data.First)) > 120 || len([]rune(data.Last)) > 120 || len([]rune(data.Address)) > 600 || data.National != "" && !regexp.MustCompile("^[0-9]{13}$").MatchString(data.National) {
			writeJSON(w, 400, map[string]string{"error": "ตรวจสอบข้อมูลและเลขบัตร 13 หลัก"})
			return
		}
		b, _ := json.Marshal(data)
		v, e := encryptSecret(string(b))
		if e != nil {
			http.Error(w, "เข้ารหัสไม่สำเร็จ", 500)
			return
		}
		if a.db.QueryRowContext(ctx, "update members set private_info=$3 where admin_id=$1 and id=$2 and deleted_at is null returning id", admin, id, v).Scan(&id) != nil {
			http.Error(w, "บันทึกไม่สำเร็จ", 500)
			return
		}
	default:
		w.WriteHeader(405)
		return
	}
	writeJSON(w, 200, data)
}

// Only explicitly enabled installations run destructive maintenance.
func (a *app) purgeUnused(ctx context.Context, admin string) (int64, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `delete from members m where m.admin_id=$1 and m.deleted_at is null and not m.venue_used
 and (m.created_at at time zone 'Asia/Bangkok')+interval '1 month'<=now() at time zone 'Asia/Bangkok'
 and not exists(select from bookings where member_id=m.id)
 and not exists(select from booking_payments where member_id=m.id)
 and not exists(select from booking_slip_refs where member_id=m.id)
 and not exists(select from member_booking_refunds where member_id=m.id)
 and not exists(select from players where member_id=m.id)
 and not exists(select from player_payment_events where member_id=m.id)
 and not exists(select from billing_accounts where member_id=m.id)
 and not exists(select from tournament_people t where t.admin_id=m.admin_id and
 (t.member_id=m.id or (m.phone<>'' and regexp_replace(regexp_replace(t.phone,'[^0-9]','','g'),'^66','0')=regexp_replace(regexp_replace(m.phone,'[^0-9]','','g'),'^66','0')) or
 (t.email<>'' and lower(t.email)=lower(coalesce(nullif(m.contact_email,''),(select email from public_users where id=m.public_user_id))))))
 `, admin)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

func (a *app) runMemberJobs(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	lastCleanup := ""
	for {
		now := time.Now().In(memberSalesLocation)
		day := now.Format("2006-01-02")
		cleanup := os.Getenv("LIVEMATCH_PURGE_UNUSED_MEMBERS") == "true" && lastCleanup != day && now.Hour() >= 3
		rows, err := a.db.QueryContext(ctx, `select id from admin_users where disabled_at is null and (($1 and exists(select 1 from admin_features f where f.admin_id=admin_users.id and f.member_enabled)) or id in(select admin_id from member_rank_settings where config->>'enabled'='true' and (evaluated_at is null or evaluated_at<$2)))`, cleanup, rankMonday(now))
		if err == nil {
			var ids []string
			for rows.Next() {
				var id string
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				if err := a.evaluateRanks(ctx, id, now); err != nil && !errors.Is(err, sql.ErrNoRows) {
					log.Print("rank evaluation failed")
				}
				if cleanup {
					if _, err := a.purgeUnused(ctx, id); err != nil {
						log.Print("member cleanup skipped")
					}
				}
			}
			if cleanup {
				lastCleanup = day
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
