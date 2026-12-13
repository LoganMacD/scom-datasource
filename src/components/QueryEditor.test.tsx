import React from 'react';
import { render } from '@testing-library/react';

import type { DataSource } from '../datasource';
import { DEFAULT_QUERY, MyQuery } from '../types';
import { QueryEditor } from './QueryEditor';

// The pickers load from the data source; stub them so the test only sees what
// the editor itself saves.
jest.mock('./ClassGroupPicker', () => ({ ClassGroupPicker: () => null }));
jest.mock('./InstancePicker', () => ({ InstancePicker: () => null }));
jest.mock('./CounterPicker', () => ({ CounterPicker: () => null }));
jest.mock('./PropertyPicker', () => ({ PropertyPicker: () => null }));
jest.mock('./AlertFilters', () => ({ AlertFilters: () => null }));

function renderEditor(query: MyQuery) {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const props = { query, onChange, onRunQuery, datasource: {} as DataSource } as unknown as React.ComponentProps<
    typeof QueryEditor
  >;
  render(<QueryEditor {...props} />);
  return { onChange, onRunQuery };
}

describe('QueryEditor defaults', () => {
  it('gives a query with no type the defaults, without running it', () => {
    // What Grafana 13.3.2 handed a new panel's first query.
    const { onChange, onRunQuery } = renderEditor({ refId: 'A', datasource: { uid: 'scom' } } as MyQuery);
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith({ refId: 'A', datasource: { uid: 'scom' }, ...DEFAULT_QUERY });
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it('leaves a saved query alone, even one without the newer default fields', () => {
    const { onChange } = renderEditor({ refId: 'A', queryType: 'performance' } as MyQuery);
    expect(onChange).not.toHaveBeenCalled();
  });

  it('leaves an annotation query alone', () => {
    const { onChange } = renderEditor({ refId: 'Anno', queryType: 'alerts', resolutionStateFilter: [] } as MyQuery);
    expect(onChange).not.toHaveBeenCalled();
  });
});
