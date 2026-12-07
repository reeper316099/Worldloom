import { describe, expect, it } from 'vitest';
import { allFolders, height, repath } from '../src/pagefolders';

describe('page folders', () => {
  it('lists ancestors once', () => {
    expect(allFolders(['Keep/Cellar', 'Keep/Attic', 'Town'])).toEqual(['Keep', 'Keep/Attic', 'Keep/Cellar', 'Town']);
  });
  it('moves a folder with everything under it, and nothing that only shares a prefix', () => {
    expect(repath('Keep/Cellar/Well', 'Keep/Cellar', 'Town/Cellar')).toBe('Town/Cellar/Well');
    expect(repath('Keep', 'Keep', 'Castle')).toBe('Castle');
    expect(repath('Keeper', 'Keep', 'Castle')).toBe('Keeper');
    expect(repath('Keep/Cellar', 'Keep', '')).toBe('Cellar');
  });
  it('measures nesting height', () => {
    expect(height('Keep', ['Keep', 'Keep/A', 'Keep/A/B', 'Town'])).toBe(3);
  });
});
