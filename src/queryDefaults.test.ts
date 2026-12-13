import { withQueryDefaults } from './queryDefaults';
import { DEFAULT_QUERY, MyQuery } from './types';

describe('withQueryDefaults', () => {
  it('gives a query with only a refId the defaults', () => {
    const filled = withQueryDefaults({ refId: 'A' } as MyQuery);
    expect(filled).toEqual({ refId: 'A', ...DEFAULT_QUERY });
  });

  it('never overwrites a field the query has', () => {
    const query = {
      refId: 'A',
      queryType: 'alerts',
      aggregation: 'raw',
      resolutionStateFilter: [],
      stateColors: false,
    } as MyQuery;
    // Fields it lacks may be filled in; every field it has keeps its value.
    expect(withQueryDefaults(query)).toMatchObject(query);
  });

  it('does not share the default arrays', () => {
    const filled = withQueryDefaults({ refId: 'A' } as MyQuery);
    expect(filled.resolutionStateFilter).not.toBe(DEFAULT_QUERY.resolutionStateFilter);
  });
});
