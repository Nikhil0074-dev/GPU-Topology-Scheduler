'use client';
import { useState } from 'react';
import { api } from '../../lib/api';

type Out = { result: { nodes: string[] | null; scores: number[] | null; reason?: string }; nodes: { node: string; result: string }[]; capacity: number };

export default function Simulator() {
  const [pods, setPods] = useState(2);
  const [gpus, setGpus] = useState(8);
  const [out, setOut] = useState<Out>();
  const [error, setError] = useState('');
  const run = () => api<Out>('/api/v1/simulate', { job: { pods, gpus } })
    .then(o => { setOut(o); setError(''); }).catch(e => { setOut(undefined); setError(String(e.message)); });
  return (
    <main>
      <h1>Simulator</h1>
      <p>Pods <input type="number" min={1} value={pods} onChange={e => setPods(+e.target.value)} />{' '}
        GPUs per pod <input type="number" min={1} value={gpus} onChange={e => setGpus(+e.target.value)} />{' '}
        <button onClick={run}>Run</button></p>
      <p>{error}</p>
      {out && <>
        <h2>{out.result.reason || out.result.nodes?.map((n, i) => `${n} (${out.result.scores?.[i]})`).join(', ')}</h2>
        <p>{out.capacity} such jobs fit.</p>
        <ul>{out.nodes.map(v => <li key={v.node}>{v.node}: {v.result}</li>)}</ul>
      </>}
    </main>
  );
}
