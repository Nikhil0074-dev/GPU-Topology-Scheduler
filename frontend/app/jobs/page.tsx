'use client';
import Table from '../../lib/Table';

export default function Page() {
  return <Table<Record<string, string>[]> title="Jobs" url="/api/v1/jobs" head={['Pod', 'Node', 'Phase', 'Group', 'Queue']} empty="No jobs. They appear in live mode only."
    rows={d => d.map(j => [j.pod, j.node || 'waiting', j.phase, j.group, j.queue])} />;
}
