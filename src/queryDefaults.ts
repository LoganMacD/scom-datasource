import { DEFAULT_QUERY, MyQuery } from './types';

// withQueryDefaults fills DEFAULT_QUERY into the fields a query doesn't have
// and leaves every field it has alone.
//
// Grafana applies getDefaultQuery when a query is added with "Add query", but
// on Grafana 13.3.2 the first query of a brand-new panel arrived with only its
// refId and data source: no query type, so the editor showed no fields, and
// once Performance was clicked it ran raw instead of auto, without state
// colours. The query editor calls this for a query with no queryType. Such a
// query has never run (filterQuery skips it and the backend rejects it as an
// unsupported query type), so no saved, working query is changed.
export function withQueryDefaults(query: MyQuery): MyQuery {
  const filled: Record<string, unknown> = { ...query };
  for (const [key, value] of Object.entries(DEFAULT_QUERY)) {
    if (filled[key] === undefined) {
      filled[key] = Array.isArray(value) ? [...value] : value;
    }
  }
  return filled as unknown as MyQuery;
}
