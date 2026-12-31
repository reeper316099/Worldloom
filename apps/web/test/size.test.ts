import { describe, expect, it } from 'vitest';
import { formatBytes } from '../src/size';

describe('formatBytes', () => {
  it('picks a unit and never shows a non-empty world as 0', () => {
    expect([0, 1, 840_000, 999_499, 999_500, 3_240_000, 999_949_999, 999_950_000, 1_400_000_000].map(formatBytes))
      .toEqual(['0 KB', '1 KB', '840 KB', '999 KB', '1.0 MB', '3.2 MB', '999.9 MB', '1.0 GB', '1.4 GB']);
  });
});
