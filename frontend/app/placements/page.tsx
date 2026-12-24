'use client';
import { useEffect, useState } from 'react';
import { api } from '../../lib/api';

type Placement = { id: string; time: string; pod: string; decision: string };

export default function Placements() {
  const [list, setList] = useState<Placement[]>([]);
  const [message, setMessage] = useState('Loading');
  useEffect(() => {
    api<Placement[]>('/api/v1/placements')
      .then(l => { setList([...l].reverse()); setMessage(l.length ? '' : 'No saved placements. They are recorded in live mode only.'); })
      .catch(e => setMessage(String(e.message)));
  }, []);
  return (
    <main>
      <h1>Placements</h1>
      <p>{message}</p>
      <ul>{list.map(p => <li key={p.id}>{new Date(p.time).toLocaleString()} {p.pod}: {p.decision}</li>)}</ul>
    </main>
  );
}
