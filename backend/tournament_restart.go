package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func canRestartTournamentMatch(status string, locked bool) bool {
	return !locked && slices.Contains([]string{"live", "interval", "suspended", "awaiting_confirmation"}, status)
}

func resetTournamentScoreState(state map[string]any, epoch string) {
	for _, key := range []string{
		"winner", "actualStart", "actualEnd", "durationMinutes", "umpireNote", "umpireConfirmedAt", "endReason",
		"lastEvent", "lastEventPayload", "serverCorrection", "receiverPlayerIndex", "scoreHistory",
	} {
		delete(state, key)
	}
	state["status"], state["locked"], state["scoreEpoch"] = "scheduled", false, epoch
	state["currentSet"], state["shuttlesUsed"] = 1, 0
	state["sets"] = []any{map[string]any{"setNumber": 1, "scoreA": 0, "scoreB": 0}}
	state["servingTeam"], state["servingPlayerIndex"], state["endsSwapped"] = "A", 0, false
	state["courtPositions"] = map[string]any{"A": []any{0, 1}, "B": []any{0, 1}}
	state["manualServerSwaps"], state["timeoutsUsed"] = map[string]any{}, map[string]any{"A": 0, "B": 0}
	state["cards"], state["timeline"] = []any{}, []any{}
}

func restartTournamentMatchTx(ctx context.Context, tx *sql.Tx, p tournamentPrincipal, tournamentID, matchID, eventID, reason string, version int64, state map[string]any) error {
	sets, _ := state["sets"].([]any)
	scores := make([]string, 0, len(sets))
	for _, item := range sets {
		set, _ := item.(map[string]any)
		scores = append(scores, fmt.Sprintf("%d–%d", intValueForTournament(set["scoreA"], 0), intValueForTournament(set["scoreB"], 0)))
	}
	audit, err := json.Marshal(map[string]any{"version": version, "before": state, "previousScore": strings.Join(scores, " · ")})
	if err != nil {
		return err
	}
	resetTournamentScoreState(state, randHex(16))
	state["id"], state["version"] = matchID, version+1
	state["updatedBy"] = p.Name
	next, err := json.Marshal(state)
	if err != nil {
		return err
	}
	// Retain started_at as evidence that this draw has already been used,
	// while the score display returns to the opening setup.
	if _, err = tx.ExecContext(ctx, `update tournament_matches set payload=$4,status='scheduled',locked=false,
		ended_at=null,version=version+1,updated_at=now() where admin_id=$1 and tournament_id=$2 and id=$3`,
		p.AdminID, tournamentID, matchID, string(next)); err != nil {
		return err
	}
	eventPayload, _ := json.Marshal(map[string]any{"reason": reason, "scoreEpoch": state["scoreEpoch"]})
	if _, err = tx.ExecContext(ctx, `insert into tournament_match_events(match_id,tournament_id,admin_id,event_id,event_type,payload,actor_type,actor_id)
		values($1,$2,$3,$4,'restart_match',$5,$6,$7)`, matchID, tournamentID, p.AdminID, eventID, string(eventPayload), p.Role, p.ActorID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `insert into tournament_audit_logs(admin_id,tournament_id,actor_type,actor_id,actor_name,action,target_type,target_id,reason,details)
		values($1,$2,$3,$4,$5,'RESTART_MATCH','match',$6,$7,$8)`, p.AdminID, tournamentID, p.Role, p.ActorID, p.Name, matchID, reason, string(audit)); err != nil {
		return err
	}
	return insertTournamentRealtimeEventTx(ctx, tx, p.AdminID, tournamentID, matchID, "match_update", map[string]any{"match": state})
}
