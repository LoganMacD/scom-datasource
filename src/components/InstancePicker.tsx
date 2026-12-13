import React, { useCallback } from 'react';
import { ComboboxOption, InlineField, MultiCombobox } from '@grafana/ui';
import type { DataSource } from '../datasource';
import { qualifiedName } from '../instanceLabels';
import { variableOptions } from '../templating';
import { ResourceRef } from '../types';
import { useLoadError } from './useLoadError';

interface Props {
  datasource: DataSource;
  classId?: string;
  groupId?: string;
  value?: ResourceRef[];
  onChange: (value: ResourceRef[]) => void;
}

export function InstancePicker({ datasource, classId, groupId, value, onChange }: Props) {
  const disabled = !classId && !groupId;
  const { error, track } = useLoadError();

  // Dashboard variables are offered first, so a dashboard can have one
  // $server dropdown driving every panel. Each instance's path shows under
  // its name, since many share one (every computer's "C:" disk).
  const loadOptions = useCallback(
    async (search: string): Promise<ComboboxOption[]> => {
      const results = await track(datasource.searchInstances(search, classId, groupId));
      return [
        ...variableOptions(search),
        ...results.map((r) => ({ label: r.label, value: r.value, description: r.description })),
      ];
    },
    [datasource, classId, groupId, track]
  );

  return (
    <InlineField
      label="Instances"
      labelWidth={14}
      grow
      disabled={disabled}
      invalid={!!error}
      error={error}
      tooltip="Leave empty for every instance in the class or group. A multi-value dashboard variable picks several."
    >
      <MultiCombobox
        key={`${classId ?? ''}:${groupId ?? ''}`}
        options={loadOptions}
        value={(value ?? []).map((v) => ({ label: v.label, value: v.value }))}
        placeholder={disabled ? 'Choose a class or group first' : 'All instances (search to narrow)'}
        // A picked instance keeps its path in its label, so two picked "C:"
        // disks still read differently. The label is only displayed; queries
        // run on the id.
        onChange={(opts) =>
          onChange(
            opts
              .filter((o) => o.value)
              .map((o) => ({ value: String(o.value), label: qualifiedName(o.label ?? String(o.value), o.description) }))
          )
        }
      />
    </InlineField>
  );
}
