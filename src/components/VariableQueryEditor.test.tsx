import React from 'react';
import { render, screen } from '@testing-library/react';

import type { DataSource } from '../datasource';
import { SCOMVariableQuery } from '../types';
import { VariableQueryEditor } from './VariableQueryEditor';

// The class picker is stubbed with buttons that pick or clear a class, so the
// test sees what the editor saves.
jest.mock('./ClassGroupPicker', () => ({
  ClassGroupPicker: ({ onChange }: { onChange: (v?: { value: string; label: string }) => void }) => (
    <>
      <button onClick={() => onChange({ value: 'class-2', label: 'Logical Disk' })}>pick class</button>
      <button onClick={() => onChange(undefined)}>clear class</button>
    </>
  ),
}));

function renderEditor(query: SCOMVariableQuery | undefined) {
  const onChange = jest.fn();
  const props = {
    query,
    onChange,
    onRunQuery: jest.fn(),
    datasource: {} as DataSource,
  } as unknown as React.ComponentProps<typeof VariableQueryEditor>;
  render(<VariableQueryEditor {...props} />);
  return onChange;
}

describe('VariableQueryEditor showPath', () => {
  it('turns showPath on for a new variable when its class is picked', () => {
    const onChange = renderEditor(undefined);
    screen.getByText('pick class').click();
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ class: { value: 'class-2', label: 'Logical Disk' }, showPath: true })
    );
  });

  it('keeps showPath off when a variable saved without it is edited', () => {
    const onChange = renderEditor({ refId: 'V', class: { value: 'class-1', label: 'Windows Computer' } });
    expect(screen.getByLabelText('Show path')).not.toBeChecked();
    screen.getByText('pick class').click();
    expect(onChange.mock.calls[0][0].showPath).toBe(false);
  });

  it('keeps showPath off when an old variable has its class cleared', () => {
    // Clearing the class is an edit, so it pins showPath: false; a variable
    // re-rendered with no class must not then look new.
    const onChange = renderEditor({ refId: 'V', class: { value: 'class-1', label: 'Windows Computer' } });
    screen.getByText('clear class').click();
    const cleared = onChange.mock.calls[0][0];
    expect(cleared.class).toBeUndefined();
    expect(cleared.showPath).toBe(false);
  });

  it('saves no showPath on a classes or groups variable', () => {
    // A new variable switched to listing classes, and a classes variable
    // switched to groups: neither lists instances, so neither gets a path.
    const onNew = renderEditor(undefined);
    screen.getAllByText('Classes')[0].click();
    expect(onNew.mock.calls[0][0].type).toBe('classes');
    expect(onNew.mock.calls[0][0]).not.toHaveProperty('showPath');

    const onClasses = renderEditor({ refId: 'V', type: 'classes' });
    screen.getAllByText('Groups')[1].click();
    expect(onClasses.mock.calls[0][0].type).toBe('groups');
    expect(onClasses.mock.calls[0][0]).not.toHaveProperty('showPath');
  });

  it('keeps showPath off once a user has turned it off', () => {
    const onChange = renderEditor({ refId: 'V', showPath: false });
    screen.getByText('pick class').click();
    expect(onChange.mock.calls[0][0].showPath).toBe(false);
  });
});
