import { Activity } from 'lucide-react';
import { describe, expect, it } from 'vitest';
import { NAV_ITEMS } from './navItems';

describe('NAV_ITEMS', () => {
  it('draws Host vitals with the still Activity icon, not the animated one that starts from an empty path', () => {
    const vitals = NAV_ITEMS.find((item) => item.tab === 'vitals');
    expect(vitals?.icon).toBe(Activity);
  });
});
