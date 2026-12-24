'use client';
import { useNodes, Node } from '../../lib/useNodes';

const group = (nodes: Node[], key: (n: Node) => string) =>
  nodes.reduce<Record<string, Node[]>>((m, n) => { (m[key(n)] ||= []).push(n); return m; }, {});

export default function Network() {
  const { nodes, error } = useNodes();
  return (
    <main>
      <h1>InfiniBand network</h1><p>{error}</p>
      {Object.entries(group(nodes, n => n.inventory.spine || 'unknown spine')).map(([spine, under]) => (
        <section key={spine}><h2>{spine}</h2><ul>
          {Object.entries(group(under, n => n.inventory.leaf || 'unknown leaf')).map(([leaf, list]) => (
            <li key={leaf}>{leaf}<ul>{list.map(n => <li key={n.name}>{n.name}: port {n.inventory.ib ? 'active' : 'not active'}</li>)}</ul></li>))}
        </ul></section>))}
    </main>
  );
}
