export type ExportCell = string | number | null | undefined;

export function exportAdminCsv(filename: string, columns: string[], rows: ExportCell[][]) {
  function escape(value: ExportCell) {
    const text = String(value ?? '');
    const safe = typeof value === 'string' && /^(?:[\s\uFEFF]*[=+\-@]|[\t\r\n])/u.test(text.normalize('NFKC')) ? "'" + text : text;
    return '"' + safe.replaceAll('"', '""') + '"';
  }
  const csv = [columns, ...rows].map((row) => row.map(escape).join(',')).join('\r\n');
  const url = URL.createObjectURL(new Blob(['\uFEFF', csv, '\r\n'], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
