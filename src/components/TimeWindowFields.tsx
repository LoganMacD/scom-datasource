import React, { ChangeEvent } from 'react';
import { InlineField, InlineSwitch, Input, Stack } from '@grafana/ui';

// Native before/after comparisons for performance queries: a time window per
// query, splitting each series into periods, and drawing them edge to edge.
// The backend does the work (pkg/scom/perfwindow.go); every field takes
// dashboard variables. Free text runs the query on blur, like the legend.

interface Props {
  timeFrom?: string;
  timeTo?: string;
  splitAt?: string;
  periodNames?: string;
  extendToEdges?: boolean;
  onTimeFromChange: (value: string) => void;
  onTimeToChange: (value: string) => void;
  onSplitAtChange: (value: string) => void;
  onPeriodNamesChange: (value: string) => void;
  onExtendToEdgesChange: (value: boolean) => void;
  onRunQuery: () => void;
}

const TIME_HELP =
  'A dashboard variable such as $cutover, epoch milliseconds, or an ISO 8601 date with a time zone (2026-05-17T10:30:00+02:00).';

export function TimeWindowFields(props: Props) {
  const { timeFrom, timeTo, splitAt, periodNames, extendToEdges, onRunQuery } = props;
  const text = (fn: (v: string) => void) => (e: ChangeEvent<HTMLInputElement>) => fn(e.target.value);

  return (
    <>
      <InlineField
        label="Window"
        labelWidth={14}
        tooltip={`Reads only this part of the dashboard's time range, e.g. one server until $cutover and another from $cutover, each as its own query, with no transformations. Blank uses the dashboard's start or end. To is exclusive, so two queries sharing a time never both show the sample at it. ${TIME_HELP}`}
      >
        <Stack direction="row" gap={0.5}>
          <Input
            width={24}
            value={timeFrom ?? ''}
            placeholder="From: dashboard start"
            aria-label="Time window from"
            onChange={text(props.onTimeFromChange)}
            onBlur={onRunQuery}
          />
          <Input
            width={24}
            value={timeTo ?? ''}
            placeholder="To: dashboard end"
            aria-label="Time window to"
            onChange={text(props.onTimeToChange)}
            onBlur={onRunQuery}
          />
        </Stack>
      </InlineField>
      <InlineField
        label="Split at"
        labelWidth={14}
        grow
        tooltip={`Cuts every series into periods at these times (comma-separated, ascending), one series per period, e.g. the same server before and after a CPU was added. ${TIME_HELP} The legend gets {{period}}; a legend without it has the period appended.`}
      >
        <Input
          value={splitAt ?? ''}
          placeholder="e.g. $cutover,$cutover2"
          aria-label="Split at"
          onChange={text(props.onSplitAtChange)}
          onBlur={onRunQuery}
        />
      </InlineField>
      {!!splitAt && (
        <InlineField
          label="Periods"
          labelWidth={14}
          grow
          tooltip="One name per period, comma-separated: one more name than there are split times. Missing names become Period 1, Period 2, ... Colour a period with an override on fields whose name matches it."
        >
          <Input
            value={periodNames ?? ''}
            placeholder="e.g. Before,After"
            aria-label="Period names"
            onChange={text(props.onPeriodNamesChange)}
            onBlur={onRunQuery}
          />
        </InlineField>
      )}
      {(!!timeFrom || !!timeTo || !!splitAt) && (
        <InlineField
          label="Extend"
          labelWidth={14}
          tooltip="Draws each window or period edge to edge by repeating its own first and last sample at the window or split time, so adjacent periods meet instead of leaving a gap as wide as the data interval (a whole day with daily data). Only that gap is closed: a sample more than one interval from the edge (a server that stopped reporting) keeps its gap. Values never cross into the next period, so Max, Min and Last are unchanged; Mean and Count include the repeated samples."
        >
          <InlineSwitch
            value={!!extendToEdges}
            onChange={(e) => props.onExtendToEdgesChange(e.currentTarget.checked)}
          />
        </InlineField>
      )}
    </>
  );
}
