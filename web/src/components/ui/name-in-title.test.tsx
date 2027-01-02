import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { NameInTitle } from './name-in-title';

it('shows the name as code and keeps the title plain text', () => {
  render(<h2>Rotate <NameInTitle>laptop</NameInTitle> on <NameInTitle>lab</NameInTitle>?</h2>);
  expect(screen.getByRole('heading', { name: 'Rotate laptop on lab?' })).toBeInTheDocument();
  expect(screen.getByText('laptop').tagName).toBe('CODE');
});
