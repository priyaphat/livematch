export function RegistrationLoadStatus({ loading, error, retry }: {
  loading: boolean;
  error: string;
  retry: () => void;
}) {
  if (loading) return <p role="status" className="py-5 text-sm">กำลังโหลดรายการ...</p>;
  if (!error) return null;
  return (
    <div role="alert" className="my-3 flex flex-wrap items-center gap-3 rounded-lg border border-red-400 p-3 text-sm">
      <span>{error}</span>
      <button type="button" className="rounded border px-3 py-1 font-semibold" onClick={retry}>ลองใหม่</button>
    </div>
  );
}
