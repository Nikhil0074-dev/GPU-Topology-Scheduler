'use client';
import Table from '../../lib/Table';

export default function Page() {
  return <Table<Record<string, unknown>> title="Server settings" url="/api/v1/settings" head={['Setting', 'Value']} empty="Nothing to show."
    rows={d => Object.entries(d)} />;
}
