import { describe, expect, it } from 'vitest';
import { oneOfEach, softwareKey, type Software } from './software';

const f = (id: string, version: string, o: Partial<Software> = {}): Software => ({ id, name: 'Paint', os: 'android', source: 'file', packageName: 'org.example.paint', version, sha256: '', size: 1, active: false, createdAt: `2026-01-0${id}`, ...o });

describe('software', () => {
  it('knows versions of the same software by id, else by name', () => {
    expect(softwareKey(f('1', '1'))).toBe(softwareKey(f('2', '2', { name: 'Other', packageName: 'ORG.example.paint' })));
    expect(softwareKey(f('1', '1', { packageName: '' }))).toBe(softwareKey(f('2', '2', { packageName: undefined, name: 'paint' })));
    expect(softwareKey(f('1', '1'))).not.toBe(softwareKey(f('1', '1', { os: 'windows' })));
  });
  it('sends one version of each: the active one, else the newest', () => {
    const ids = (...l: Software[]) => oneOfEach(l).map((x) => x.id);
    expect(ids(f('1', '1.9'), f('2', '1.10'), f('3', '1.2'))).toEqual(['2']);
    expect(ids(f('1', '1.9', { active: true }), f('2', '1.10'))).toEqual(['1']);
    expect(ids(f('2', '1.10'), f('1', '1.9', { active: true }))).toEqual(['1']);
    expect(ids(f('1', '1'), f('2', '1', { packageName: 'org.other' }))).toEqual(['1', '2']);
  });
});
