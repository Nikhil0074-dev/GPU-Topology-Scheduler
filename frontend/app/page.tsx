'use client';
import { useEffect, useState } from 'react';

type Node = { name: string; used: number; inventory: { leaf: string; gpus: { tempC: number; limitC: number }[] } };

export default function Overview() {
  const [nodes, setNodes] = useState<Node[]>([]);
  const [token, setToken] = useState('');
  useEffect(() => setToken(sessionStorage.getItem('token') || ''), []);
  const [error, setError] = useState('');
  useEffect(() => {
    const load = () => fetch('/api/v1/topology/nodes', { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      .then(async r => { if (!r.ok) throw new Error(await r.text()); setNodes(await r.json()); setError(''); })
      .catch(e => setError(String(e.message)));
    load();
    const t = setInterval(load, 5000);
    return () => clearInterval(t);
  }, [token]);
  const total = nodes.reduce((s, n) => s + n.inventory.gpus.length, 0);
  const used = nodes.reduce((s, n) => s + n.used, 0);
  return (
    <main>
      <h1>Cluster overview</h1>
      <p>API token <input type="password" value={token} onChange={e => { sessionStorage.setItem('token', e.target.value); setToken(e.target.value); }} /> {error}</p>
      <p>{nodes.length} nodes, {total} GPUs, {total - used} free</p>
      {nodes.map(n => {
        const h = Math.min(...n.inventory.gpus.map(g => g.limitC - g.tempC));
        return (
          <section key={n.name} style={{ border: `2px solid ${h < 12 ? '#ff5a4c' : '#3a4047'}`, borderRadius: 8, padding: '0 16px', marginBottom: 12 }}>
            <h2>{n.name}</h2>
            <p>{n.inventory.leaf}, {n.used} of {n.inventory.gpus.length} GPUs used, {h} °C headroom</p>
          </section>
        );
      })}
    </main>
  );
}
