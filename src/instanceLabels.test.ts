import { qualifiedName } from './instanceLabels';

describe('qualifiedName', () => {
  it('adds the qualifier in brackets', () => {
    expect(qualifiedName('C:', 'server01.example.test')).toBe('C: (server01.example.test)');
  });

  it('leaves a name without a qualifier unchanged', () => {
    expect(qualifiedName('server01.example.test')).toBe('server01.example.test');
    expect(qualifiedName('server01.example.test', '')).toBe('server01.example.test');
  });
});
