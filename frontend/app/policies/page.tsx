'use client';
import Table from '../../lib/Table';

export default function Page() {
  return <Table<{ kind: string; name: string; spec: unknown }[]> title="Policies (view only)" url="/api/v1/policies" head={['Kind', 'Name', 'Spec']} empty="No policies. Create them with kubectl in live mode."
    rows={d => d.map(p => [p.kind, p.name, JSON.stringify(p.spec)])} />;
}
