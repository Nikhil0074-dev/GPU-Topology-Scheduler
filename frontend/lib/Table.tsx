'use client';
import { useEffect, useState } from 'react';
import { api } from './api';

export default function Table<T>({ title, url, head, rows, empty }: { title: string; url: string; head: string[]; rows: (data: T) => unknown[][]; empty: string }) {
  const [data, setData] = useState<unknown[][]>();
  const [error, setError] = useState('');
  useEffect(() => {
    api<T>(url).then(d => setData(rows(d))).catch(e => setError(String(e.message)));
    // Loaded once per visit.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url]);
  return (
    <main>
      <h1>{title}</h1><p>{error || (data ? data.length === 0 && empty : 'Loading')}</p>
      {!!data?.length && <table cellPadding={6}>
        <thead><tr>{head.map(h => <th key={h}>{h}</th>)}</tr></thead>
        <tbody>{data.map((r, i) => <tr key={i}>{r.map((v, j) => <td key={j}>{String(v)}</td>)}</tr>)}</tbody>
      </table>}
    </main>
  );
}
