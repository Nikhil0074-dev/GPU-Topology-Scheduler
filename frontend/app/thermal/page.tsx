'use client';
import { useNodes } from '../../lib/useNodes';

export default function Thermal() {
  const { nodes, error } = useNodes();
  return (
    <main>
      <h1>Thermal</h1><p>{error} Current readings. Red means under 12 °C of headroom.</p>
      {nodes.map(n => (
        <section key={n.name}><h2>{n.name}</h2>
          {n.inventory.gpus.map((g, i) => (
            <div key={g.uuid} style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <span style={{ width: 50 }}>GPU {i}</span>
              <meter min={0} max={g.limitC} value={g.tempC} style={{ width: 200 }} />
              <span style={{ color: g.limitC - g.tempC < 12 ? '#ff5a4c' : undefined }}>{g.tempC} °C, {g.powerW ?? 0} W</span>
            </div>))}
        </section>))}
    </main>
  );
}
