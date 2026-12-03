import type { SchedulingMismatch } from '../api';

/** Human-readable reason for a scheduling mismatch; mirrors common.SchedulingMismatch.String() in Go. */
export const formatSchedulingMismatch = (m: SchedulingMismatch): string => {
  const prefix = m.term ? `term ${m.term}: ` : '';
  const actual = m.missing ? ' (node: <missing>)' : m.actual ? ` (node: ${m.actual})` : '';
  const values = m.values ?? [];
  switch (m.kind) {
    case 'nodeSelector':
      return `${prefix}nodeSelector ${m.key}=${values.join(',')}${actual}`;
    case 'nodeAffinity':
      return `${prefix}affinity ${m.key} ${m.operator}${values.length ? ` [${values.join(', ')}]` : ''}${actual}`;
    case 'taint':
      return `${prefix}taint ${m.key}${values[0] ? `=${values[0]}` : ''}:${m.effect} not tolerated`;
    case 'unschedulable':
      return `${prefix}node is cordoned (spec.unschedulable=true)`;
    default:
      return `${prefix}${m.kind} ${m.key ?? ''}`;
  }
};
