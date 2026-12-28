import { useEffect, useState, type ChangeEvent } from 'react';
import { Download, FileSpreadsheet, Upload, X } from 'lucide-react';
import {
  listPOSCategories,
  listPOSProducts,
  posRequest,
  type POSProductRecord,
  type POSCatalogItem,
} from '../api/posCatalog';
import type { POSPermissions } from '../api/posAccess';

const headers = [
  'บาร์โค้ด',
  'ชื่อสินค้า',
  'ประเภท',
  'จำนวน',
  'หน่วย',
  'ต้นทุน',
  'ราคา(ปลีก)',
];
const fields = [
  'barcode',
  'name',
  'category',
  'quantity',
  'unit',
  'cost',
  'price',
] as const;
type Field = (typeof fields)[number];
type Row = Record<Field, string> & {
  row: number;
  decision?: 'update' | 'skip';
};
type Location = 'primary' | 'secondary' | 'all';
const normalize = (s: string) => s.trim();
const barcodeKey = (s: string) => normalize(s).toLocaleLowerCase();
const money = (s: string) => Math.round(Number(s) * 100);
const validMoney = (s: string) =>
  s.trim() !== '' &&
  Number.isFinite(Number(s)) &&
  Number(s) >= 0 &&
  money(s) <= 1000000000;

async function loadCatalog() {
  const [first, categories] = await Promise.all([
    listPOSProducts({ page: 1, pageSize: 100, status: 'all' }),
    listPOSCategories(),
  ]);
  const products = [...first.items];
  for (let page = 2; page <= first.totalPages; page++)
    products.push(
      ...(await listPOSProducts({ page, pageSize: 100, status: 'all' })).items,
    );
  return { products, categories };
}

async function downloadWorkbook(rows: (string | number)[][], filename: string) {
  const ExcelJS = await import('exceljs');
  const workbook = new ExcelJS.Workbook();
  const sheet = workbook.addWorksheet('Sheet1', {
    views: [{ state: 'frozen', ySplit: 1 }],
  });
  sheet.columns = headers.map((header, index) => ({
    header,
    width: [23, 34, 22, 13, 16, 16, 16][index],
  }));
  sheet.getColumn(1).numFmt = '@';
  sheet.getColumn(6).numFmt = '0.00';
  sheet.getColumn(7).numFmt = '0.00';
  sheet.getRow(1).font = { bold: true, color: { argb: 'FFFFFFFF' } };
  sheet.getRow(1).fill = {
    type: 'pattern',
    pattern: 'solid',
    fgColor: { argb: 'FF176A51' },
  };
  rows.forEach((row) => sheet.addRow(row));
  const buffer = await workbook.xlsx.writeBuffer();
  const href = URL.createObjectURL(
    new Blob([buffer], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    }),
  );
  const link = document.createElement('a');
  link.href = href;
  link.download = filename;
  link.click();
  setTimeout(() => URL.revokeObjectURL(href), 5000);
}

export function ProductExcelModal({
  permissions,
  onClose,
  onImported,
  primaryName,
  secondaryName,
}: {
  permissions: POSPermissions;
  onClose: () => void;
  onImported: () => Promise<void>;
  primaryName: string;
  secondaryName: string;
}) {
  const [tab, setTab] = useState<'template' | 'import' | 'export'>('template');
  const [rows, setRows] = useState<Row[]>([]);
  const [products, setProducts] = useState<POSProductRecord[]>([]);
  const [categories, setCategories] = useState<POSCatalogItem[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState('');
  const [location, setLocation] = useState<Location>('primary');
  const [reviewRow, setReviewRow] = useState<number | null>(null);
  const [filename, setFilename] = useState('');
  const canImport =
    permissions.products &&
    permissions.product_pricing &&
    permissions.view_costs;
  const canExport = permissions.products;
  const byBarcode = new Map<string, POSProductRecord>(
    products.filter((p) => p.barcode).map((p) => [barcodeKey(p.barcode!), p] as const),
  );
  const categoryName = (id: string) =>
    categories.find((c) => c.id === id)?.name || id;
  const counts = new Map<string, number>();
  rows.forEach((row) =>
    counts.set(
      barcodeKey(row.barcode),
      (counts.get(barcodeKey(row.barcode)) || 0) + 1,
    ),
  );
  function invalid(row: Row, field: Field) {
    const value = normalize(row[field]);
    switch (field) {
      case 'barcode':
        return (
          !value ||
          value.length > 100 ||
          (counts.get(barcodeKey(value)) || 0) > 1
        );
      case 'name':
        return !value || new TextEncoder().encode(value).length > 160;
      case 'category':
        return !value || new TextEncoder().encode(value).length > 100;
      case 'unit':
        return !value || new TextEncoder().encode(value).length > 40;
      case 'quantity':
        return !/^\d+$/.test(value) || Number(value) > 1000000;
      case 'cost':
      case 'price':
        return !validMoney(value);
    }
  }
  const selected = rows.filter((row) => row.decision !== 'skip');
  const invalidCount = selected.filter((row) =>
    fields.some((field) => invalid(row, field)),
  ).length;
  const pending = selected.filter(
    (row) =>
      byBarcode.has(barcodeKey(row.barcode)) && row.decision !== 'update',
  ).length;
  const duplicates = rows.filter((row) =>
    byBarcode.has(barcodeKey(row.barcode)),
  ).length;
  const reviewed = rows.find((row) => row.row === reviewRow);
  const previous = reviewed
    ? byBarcode.get(barcodeKey(reviewed.barcode))
    : undefined;
  useEffect(() => {
    const listener = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !busy) {
        if (reviewRow !== null) setReviewRow(null);
        else onClose();
      }
    };
    window.addEventListener('keydown', listener);
    return () => window.removeEventListener('keydown', listener);
  }, [busy, reviewRow, onClose]);
  async function chooseFile(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    setBusy(true);
    setError('');
    setResult('');
    setRows([]);
    setFilename(file.name);
    try {
      if (file.size > 10 * 1024 * 1024)
        throw new Error('ไฟล์ต้องมีขนาดไม่เกิน 10 MB');
      const ExcelJS = await import('exceljs');
      const book = new ExcelJS.Workbook();
      await book.xlsx.load(await file.arrayBuffer());
      const sheet = book.worksheets[0];
      if (
        !sheet ||
        headers.some(
          (header, index) =>
            sheet
              .getRow(1)
              .getCell(index + 1)
              .text.trim() !== header,
        )
      )
        throw new Error('หัวตารางไม่ตรงกับแบบฟอร์ม Excel');
      const parsed: Row[] = [];
      sheet.eachRow((line, index) => {
        if (index === 1) return;
        const values = fields.map((field, column) => {
          const cell = line.getCell(column + 1);
          if (
            field === 'barcode' &&
            typeof cell.value === 'number' &&
            /^0+$/.test(cell.numFmt || '')
          )
            return String(cell.value).padStart(cell.numFmt.length, '0');
          const value = cell.text.trim();
          if ((field === 'price' || field === 'cost') && validMoney(value))
            return (money(value) / 100).toFixed(2);
          return value;
        });
        if (values.every((value) => !value)) return;
        parsed.push({
          ...(Object.fromEntries(
            fields.map((field, column) => [field, values[column]]),
          ) as Record<Field, string>),
          row: index,
        });
      });
      if (!parsed.length || parsed.length > 2000)
        throw new Error('ไฟล์ต้องมีสินค้า 1–2,000 รายการ');
      const catalog = await loadCatalog();
      setProducts(catalog.products);
      setCategories(catalog.categories);
      setRows(parsed);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'อ่านไฟล์ไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }
  function changeField(row: number, field: Field, value: string) {
    setRows((current) =>
      current.map((item) =>
        item.row === row
          ? { ...item, [field]: value, decision: undefined }
          : item,
      ),
    );
  }
  async function commit() {
    if (busy || !canImport || invalidCount || pending || !selected.length)
      return;
    setBusy(true);
    setError('');
    try {
      const payload = selected.map((row) => ({
        row: row.row,
        barcode: normalize(row.barcode),
        name: normalize(row.name),
        category: normalize(row.category),
        unit: normalize(row.unit),
        quantity: Number(row.quantity),
        costSatang: money(row.cost),
        priceSatang: money(row.price),
        expected: byBarcode.get(barcodeKey(row.barcode)),
      }));
      const saved = await posRequest<{ created: number; updated: number }>(
        '/api/admin/pos/products/import',
        { method: 'POST', body: JSON.stringify({ rows: payload }) },
      );
      setResult(
        `นำเข้าสำเร็จ · สร้าง ${saved.created} รายการ · อัปเดต ${saved.updated} รายการ`,
      );
      setRows([]);
      await onImported();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'นำเข้าไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }
  async function exportFile() {
    if (!canExport || busy) return;
    setBusy(true);
    setError('');
    try {
      const catalog = await loadCatalog();
      const names = new Map(catalog.categories.map((c) => [c.id, c.name]));
      await downloadWorkbook(
        catalog.products.map((p) => [
          p.barcode || '',
          p.name,
          names.get(p.category) || p.category,
          location === 'primary'
            ? p.stockQuantity
            : location === 'secondary'
              ? p.secondaryStockQuantity
              : p.stockQuantity + p.secondaryStockQuantity,
          p.unit,
          permissions.view_costs ? (p.costSatang ?? 0) / 100 : '',
          p.priceSatang / 100,
        ]),
        `POS-products-${location}.xlsx`,
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : 'ส่งออกไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }
  function finishReview(decision: 'update' | 'skip') {
    setRows((current) =>
      current.map((row) =>
        row.row === reviewRow ? { ...row, decision } : row,
      ),
    );
    setReviewRow(null);
  }
  return (
    <div
      className="fixed inset-0 z-[100] grid place-items-center bg-black/50 p-2 sm:p-5"
      role="presentation"
    >
      <section
        role="dialog"
        aria-modal="true"
        aria-label="Excel จัดการสินค้า"
        className="flex max-h-[94vh] w-full max-w-6xl flex-col overflow-hidden rounded-2xl bg-white shadow-xl dark:bg-slate-900"
      >
        <header className="flex items-center justify-between gap-3 border-b border-slate-200 p-4 dark:border-slate-700">
          <div className="flex items-center gap-3">
            <FileSpreadsheet className="pos-accent-text h-6 w-6" />
            <div>
              <h2 className="text-lg font-bold">Excel จัดการสินค้า</h2>
              <p className="text-xs text-slate-500">แบบฟอร์มสินค้า 7 คอลัมน์</p>
            </div>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            aria-label="ปิด Excel"
            className="rounded-lg p-2 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X />
          </button>
        </header>
        <nav className="grid grid-cols-3 gap-2 border-b border-slate-200 p-3 dark:border-slate-700">
          {(
            [
              ['template', 'แบบฟอร์ม'],
              ['import', 'Import'],
              ['export', 'Export'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              disabled={busy}
              onClick={() => {
                setTab(key);
                setError('');
              }}
              className={`rounded-lg border px-3 py-2.5 text-sm font-semibold ${tab === key ? 'pos-accent-fill bg-red-600 text-white' : 'border-slate-200 dark:border-slate-700'}`}
            >
              {label}
            </button>
          ))}
        </nav>
        <div className="min-h-0 flex-1 overflow-auto p-4 sm:p-6">
          {error && (
            <p
              role="alert"
              className="mb-3 rounded-lg border border-red-500 bg-red-50 p-3 text-sm text-red-800 dark:bg-red-950 dark:text-red-200"
            >
              {error}
            </p>
          )}
          {result && (
            <p
              role="status"
              className="mb-3 rounded-lg bg-emerald-50 p-3 text-sm text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200"
            >
              {result}
            </p>
          )}
          {tab === 'template' && (
            <div className="space-y-4">
              <p className="text-sm">
                ดาวน์โหลดไฟล์แบบฟอร์มสำหรับเพิ่มหรืออัปเดตสินค้า
                ใส่บาร์โค้ดเป็นข้อความและราคาเป็นบาท
              </p>
              <div className="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-700">
                <table className="w-full text-xs">
                  <thead>
                    <tr>
                      {headers.map((h) => (
                        <th key={h} className="whitespace-nowrap p-3 text-left">
                          {h}
                        </th>
                      ))}
                    </tr>
                  </thead>
                </table>
              </div>
              <button
                className="pos-accent-fill inline-flex items-center gap-2 rounded-lg bg-red-600 px-4 py-3 text-sm font-bold text-white"
                onClick={async () => {
                  setBusy(true);
                  try {
                    await downloadWorkbook([], 'POS-product-template.xlsx');
                  } catch (e) {
                    setError(String(e));
                  } finally {
                    setBusy(false);
                  }
                }}
                disabled={busy}
              >
                <Download size={16} /> ดาวน์โหลดแบบฟอร์ม
              </button>
            </div>
          )}
          {tab === 'import' && (
            <div className="space-y-4">
              {!canImport ? (
                <p>บัญชีนี้ไม่มีสิทธิ์นำเข้าข้อมูลสินค้าและต้นทุน</p>
              ) : (
                <>
                  <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-slate-400 p-4">
                    <Upload size={22} className="pos-accent-text" />
                    <div>
                      <b>เลือกไฟล์ Excel (.xlsx)</b>
                      <p className="text-xs text-slate-500">
                        {filename ||
                          'เลือกไฟล์เพื่อดูและตรวจสอบข้อมูลก่อนบันทึก'}
                      </p>
                    </div>
                    <input
                      type="file"
                      accept=".xlsx"
                      aria-label="เลือกไฟล์ Import"
                      disabled={busy}
                      onChange={chooseFile}
                      className="ml-auto max-w-[45%] text-xs"
                    />
                  </label>
                  {rows.length > 0 && (
                    <>
                      <div className="flex flex-wrap items-center gap-3 text-sm">
                        <b>{rows.length} รายการ</b>
                        <span
                          className={
                            invalidCount
                              ? 'pos-semantic text-red-600 dark:text-red-400'
                              : ''
                          }
                        >
                          ต้องแก้ไข {invalidCount}
                        </span>
                        <span>
                          ซ้ำ {duplicates} · รอยืนยัน {pending}
                        </span>
                        <span>เลือก {selected.length}</span>
                      </div>
                      <div className="overflow-auto rounded-lg border border-slate-200 dark:border-slate-700">
                        <table className="w-full min-w-[1050px] text-xs">
                          <thead className="sticky top-0 bg-slate-100 dark:bg-slate-800">
                            <tr>
                              <th className="p-2">แถว</th>
                              {headers.map((h) => (
                                <th key={h} className="p-2 text-left">
                                  {h}
                                </th>
                              ))}
                              <th className="p-2">สถานะ</th>
                            </tr>
                          </thead>
                          <tbody>
                            {rows.map((row) => {
                              const duplicate = byBarcode.has(
                                barcodeKey(row.barcode),
                              );
                              return (
                                <tr
                                  key={row.row}
                                  className={`border-b border-slate-200 dark:border-slate-700 ${duplicate ? 'pos-semantic bg-red-50 dark:bg-red-950/20' : ''} ${row.decision === 'skip' ? 'opacity-50' : ''}`}
                                >
                                  <td className="p-2 text-center">{row.row}</td>
                                  {fields.map((field) => (
                                    <td key={field} className="p-1.5">
                                      <input
                                        aria-label={`${headers[fields.indexOf(field)]} แถว ${row.row}`}
                                        className={`w-full rounded border bg-white px-2 py-2 text-xs dark:bg-slate-900 ${invalid(row, field) || (duplicate && field === 'barcode') ? 'pos-semantic border-red-500 ring-1 ring-red-500' : 'border-slate-300 dark:border-slate-700'}`}
                                        value={row[field]}
                                        disabled={busy}
                                        onChange={(event) =>
                                          changeField(
                                            row.row,
                                            field,
                                            event.target.value,
                                          )
                                        }
                                      />
                                    </td>
                                  ))}
                                  <td className="p-2 whitespace-nowrap">
                                    {duplicate ? (
                                      <button
                                        className="rounded-lg border border-red-500 px-2 py-2 font-bold text-red-600 dark:text-red-300"
                                        onClick={() => setReviewRow(row.row)}
                                      >
                                        {row.decision === 'skip'
                                          ? 'ข้าม'
                                          : row.decision === 'update'
                                            ? 'ยืนยันแล้ว'
                                            : 'ตรวจสอบ / อัปเดต'}
                                      </button>
                                    ) : fields.some((field) =>
                                        invalid(row, field),
                                      ) ? (
                                      <span className="pos-semantic text-red-600">
                                        ต้องแก้ไข
                                      </span>
                                    ) : (
                                      <span>สินค้าใหม่</span>
                                    )}
                                  </td>
                                </tr>
                              );
                            })}
                          </tbody>
                        </table>
                      </div>
                      <p className="text-xs text-slate-500">
                        * สินค้าเดิมอัปเดตเฉพาะข้อมูลสินค้า
                        คลังหลักและคลังรองคงเดิม · ค่าบริการไม่ตัดสต็อก ·
                        สินค้าใหม่เข้าคลังหลัก
                      </p>
                    </>
                  )}
                </>
              )}
            </div>
          )}
          {tab === 'export' && (
            <div className="space-y-4">
              <p className="text-sm">
                ส่งออกแคตตาล็อกสินค้าทั้งหมดด้วยหัวตารางเดียวกับแบบฟอร์ม
              </p>
              <label className="block text-sm font-bold">
                คลังสินค้า
                <select
                  aria-label="คลังสำหรับ Export"
                  value={location}
                  onChange={(event) =>
                    setLocation(event.target.value as Location)
                  }
                  className="mt-2 block w-full max-w-sm rounded-lg border border-slate-300 bg-white p-3 dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="primary">{primaryName}</option>
                  <option value="secondary">{secondaryName}</option>
                  <option value="all">รวมทั้งสองคลัง</option>
                </select>
              </label>
              {!permissions.view_costs && (
                <p className="text-xs text-slate-500">
                  บัญชีนี้ไม่มีสิทธิ์ดูต้นทุน คอลัมน์ต้นทุนจะเว้นว่าง
                </p>
              )}
              <button
                disabled={!canExport || busy}
                onClick={exportFile}
                className="pos-accent-fill inline-flex items-center gap-2 rounded-lg bg-red-600 px-4 py-3 text-sm font-bold text-white disabled:opacity-50"
              >
                <Download size={16} /> ดาวน์โหลด Excel
              </button>
            </div>
          )}
        </div>
        {tab === 'import' && rows.length > 0 && (
          <footer className="flex items-center justify-end gap-3 border-t border-slate-200 p-4 dark:border-slate-700">
            <button
              disabled={
                busy || invalidCount > 0 || pending > 0 || !selected.length
              }
              onClick={commit}
              className="pos-accent-fill rounded-lg bg-red-600 px-4 py-3 text-sm font-bold text-white disabled:opacity-40"
            >
              {busy
                ? 'กำลังประมวลผล…'
                : `ยืนยันนำเข้า ${selected.length} รายการ`}
            </button>
          </footer>
        )}
      </section>
      {reviewed && previous && (
        <div className="fixed inset-0 z-[110] grid place-items-center bg-black/45 p-4">
          <section
            role="dialog"
            aria-modal="true"
            aria-label="ยืนยันอัปเดตสินค้าเดิม"
            className="pos-semantic max-h-[90vh] w-full max-w-lg overflow-auto rounded-2xl border-2 border-red-500 bg-white p-5 shadow-xl dark:bg-slate-900"
          >
            <h3 className="text-lg font-bold text-red-600 dark:text-red-300">
              พบบาร์โค้ดซ้ำ {reviewed.barcode}
            </h3>
            <table className="my-4 w-full text-sm">
              <thead>
                <tr>
                  <th className="text-left">ข้อมูล</th>
                  <th>เดิม</th>
                  <th>ใหม่</th>
                </tr>
              </thead>
              <tbody>
                {[
                  ['ชื่อ', previous.name, reviewed.name],
                  [
                    'ประเภท',
                    categoryName(previous.category),
                    reviewed.category,
                  ],
                  ['หน่วย', previous.unit, reviewed.unit],
                  [
                    'ต้นทุน',
                    ((previous.costSatang ?? 0) / 100).toFixed(2),
                    reviewed.cost,
                  ],
                  [
                    'ราคาปลีก',
                    (previous.priceSatang / 100).toFixed(2),
                    reviewed.price,
                  ],
                ].map(([label, oldValue, newValue]) => (
                  <tr
                    key={label}
                    className="border-b border-slate-200 dark:border-slate-700"
                  >
                    <td className="py-2">{label}</td>
                    <td className="p-2">{oldValue}</td>
                    <td
                      className={`p-2 ${oldValue !== newValue ? 'border border-red-500 text-red-600 dark:text-red-300' : ''}`}
                    >
                      {newValue}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="rounded-lg bg-red-50 p-3 text-xs font-semibold text-red-800 dark:bg-red-950 dark:text-red-200">
              * หมายเหตุ: อัปเดตเฉพาะข้อมูลสินค้า
              จำนวนสต็อกเดิมทั้งสองคลังจะไม่เปลี่ยนแปลง
            </p>
            <div className="mt-4 flex flex-wrap justify-end gap-2">
              <button
                className="rounded-lg border p-3 text-sm"
                onClick={() => setReviewRow(null)}
              >
                ยกเลิก
              </button>
              <button
                className="rounded-lg border p-3 text-sm"
                onClick={() => finishReview('skip')}
              >
                ข้ามสินค้า
              </button>
              <button
                className="pos-accent-fill rounded-lg bg-red-600 p-3 text-sm font-bold text-white"
                onClick={() => finishReview('update')}
              >
                ยืนยันอัปเดต
              </button>
            </div>
          </section>
        </div>
      )}
    </div>
  );
}
