'use client';
import { useEffect, useState } from 'react';
import { api } from './api';

export type GPU = { uuid: string; model?: string; tempC: number; limitC: number; powerW?: number; healthy: boolean; nvlink: boolean; switch?: boolean; peers?: number[]; numa: number };
export type Node = { name: string; used: number; inventory: { leaf: string; spine?: string; ib: boolean; gpus: GPU[] } };

export function useNodes() {
  const [nodes, setNodes] = useState<Node[]>([]);
  const [error, setError] = useState('');
  useEffect(() => {
    const load = () => api<Node[]>('/api/v1/topology/nodes')
      .then(n => { setNodes(n); setError(''); }).catch(e => setError(String(e.message)));
    load();
    const t = setInterval(load, 5000);
    return () => clearInterval(t);
  }, []);
  return { nodes, error };
}
