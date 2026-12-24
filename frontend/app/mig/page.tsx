'use client';
import Table from '../../lib/Table';

export default function Page() {
  return <Table<{ name: string; mig?: Record<string, number> }[]> title="MIG instances" url="/api/v1/topology/nodes" head={['Node', 'Profile', 'Instances']} empty="No MIG instances. The demo cluster has none."
    rows={d => d.flatMap(n => Object.entries(n.mig || {}).map(([p, c]) => [n.name, p, c]))} />;
}
