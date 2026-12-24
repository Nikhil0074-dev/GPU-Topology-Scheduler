'use client';
import { useNodes } from '../../lib/useNodes';

export default function Topology() {
  const { nodes, error } = useNodes();
  return (
    <main>
      <h1>GPU topology</h1><p>{error}</p>
      {nodes.map(n => (
        <section key={n.name}><h2>{n.name}</h2>
          <table cellPadding={6}><thead><tr><th>GPU</th><th>Model</th><th>NUMA</th><th>NVLink path</th><th>Healthy</th></tr></thead>
            <tbody>{n.inventory.gpus.map((g, i) => (
              <tr key={g.uuid}><td>{i}</td><td>{g.model}</td><td>{g.numa}</td>
                <td>{g.switch ? 'NVSwitch' : g.peers?.length ? `GPU ${g.peers.join(', ')}` : 'none'}</td>
                <td>{g.healthy ? 'yes' : 'no'}</td></tr>))}
            </tbody></table>
        </section>))}
    </main>
  );
}
