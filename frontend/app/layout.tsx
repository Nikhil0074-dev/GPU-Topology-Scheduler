export const metadata = { title: 'GPU Cluster Overview' };
export default function Layout({ children }: { children: React.ReactNode }) {
  return <html lang="en"><body style={{ font: '16px system-ui', maxWidth: 800, margin: 'auto', padding: 16, background: '#16191d', color: '#e8eaec' }}><nav style={{ display: 'flex', flexWrap: 'wrap', gap: 16 }}>{[['/', 'Overview'], ['/topology', 'Topology'], ['/network', 'Network'], ['/thermal', 'Thermal'], ['/simulator', 'Simulator'], ['/placements', 'Placements'], ['/mig', 'MIG'], ['/jobs', 'Jobs'], ['/policies', 'Policies'], ['/settings', 'Settings']].map(([h, t]) => <a key={h} href={h} style={{ color: '#7dffc0' }}>{t}</a>)}</nav>{children}</body></html>;
}
