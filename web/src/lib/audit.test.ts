import { expect, it } from 'vitest';
import { auditDetails } from './audit';

it('puts the details of an entry on one line, without ids and empty values', () => {
  expect(auditDetails('{"command":"c1","software":"Paint 1.2","group":"School","message":""}')).toBe('software: Paint 1.2 · group: School');
  expect(auditDetails('{"softwareGroupIds":["01MAKA4FG7X7YFFZVYXSZFK8PK"],"groups":["School","Fun"],"days":3,"on":false}')).toBe('groups: School, Fun · days: 3 · on: false');
  expect(auditDetails('["a","b"]')).toBe('a, b');
  for (const none of ['', '{}', 'null', '{']) expect(auditDetails(none)).toBe('');
});
