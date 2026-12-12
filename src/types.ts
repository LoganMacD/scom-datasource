import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type AuthType = 'sql' | 'ntlm' | 'kerberos';

export interface ConnectionOptions {
  host: string;
  port: string;
  instanceName?: string; // named instance, e.g. "SCOM"; leave blank for the default instance
  database: string;
  authType: AuthType;
  username?: string;
  domain?: string; // ntlm
  realm?: string; // kerberos
  encrypt: string; // 'true' | 'false' | 'disable' | 'strict'
  trustServerCertificate: boolean;
}

export const DEFAULT_CONNECTION: ConnectionOptions = {
  host: '',
  port: '1433',
  database: '',
  authType: 'sql',
  encrypt: 'true',
  trustServerCertificate: false,
};

/**
 * These are options configured for each DataSource instance
 */
export interface MyDataSourceOptions extends DataSourceJsonData {
  operational: ConnectionOptions;
  warehouse: ConnectionOptions;
  warehouseSameAsOperational?: boolean;
}

/**
 * Values that are used in the backend, but never sent over HTTP to the frontend
 */
export interface MySecureJsonData {
  operationalPassword?: string;
  warehousePassword?: string;
}

export type SCOMQueryType = 'performance' | 'alerts' | 'health' | 'properties' | 'health-tree';

// 'auto' picks raw/hourly/daily per request from the time range, the panel's
// point budget and the warehouse's retention — see choosePerfGrain in
// pkg/scom/perfgrain.go. An unset aggregation (queries saved before 'auto'
// existed, or without the default) has always run as 'raw' and still does.
export type Aggregation = 'auto' | 'raw' | 'hourly' | 'daily';

// Which hourly/daily statistic a performance query plots. Left unset, the
// backend plots the average, as it always did — see Statistic in
// pkg/scom/performance.go. Raw data is single samples, so it ignores this.
export type Statistic = 'average' | 'min' | 'max';

// What a Health query returns. Left unset, the backend treats it the same as
// 'both' — see HealthMode in pkg/scom/query.go. 'timeline' returns each
// entity's state over the time range, for a State timeline panel.
export type HealthMode = 'current' | 'history' | 'both' | 'timeline';

// Which database an Alerts query reads from. Left unset, the backend treats
// it the same as 'operational' — see AlertSource in pkg/scom/query.go. The
// warehouse keeps alert history far longer than the Operational database,
// at the cost of the Owner field, an approximated last-modified time, and
// only supporting the 'raised' time filter — see QueryAlertsWarehouse in
// pkg/scom/alerts.go.
export type AlertSource = 'operational' | 'warehouse';

// How an Alerts query uses the time range. Left unset, the backend treats it
// the same as 'raised' — see AlertTimeFilter in pkg/scom/alerts.go.
// 'active' finds alerts open at any point in the range, so an alert raised
// yesterday that's still open shows on a "last hour" dashboard.
export type AlertTimeFilter = 'raised' | 'active' | 'ignore';

export interface ResourceRef {
  value: string;
  label: string;
}

// class/group/instances/counters carry {value,label} pairs (rather than bare
// ids) so the query editor can redisplay a saved query's selections without
// a round trip to re-resolve a GUID into a human-readable label.
export interface MyQuery extends DataQuery {
  queryType: SCOMQueryType;
  class?: ResourceRef;
  group?: ResourceRef;
  // 'health-tree' normally requires exactly one instance here (see
  // filterQuery in datasource.ts and healthTreeInstanceID in
  // pkg/scom/query.go) — it renders a single object's full SCOM monitor
  // tree, unlike every other query type where "zero instances" means
  // "everything in scope." The one exception is a group scope with no
  // instances narrowed down: that renders the group's own health rollup
  // (see the QueryTypeHealthTree branch in pkg/scom/query.go's Run).
  instances?: ResourceRef[];
  // Performance counters are picked in three steps: object (e.g. "Process"),
  // then counter name (e.g. "Working Set") within that object, then
  // optionally specific instances (e.g. "cshost") to narrow further. With
  // object/counterName chosen but counters empty, the query runs against
  // every instance reporting that counter.
  object?: ResourceRef;
  counterName?: ResourceRef;
  counters?: ResourceRef[];
  aggregation?: Aggregation;
  statistic?: Statistic;
  // Overrides the default series legend ("Object - Counter [Instance]
  // (Entity)"), which reads every field there is and gets unwieldy fast.
  // Supports {{object}}, {{counter}}, {{instance}}, {{entity}}, {{host}},
  // {{path}} and {{period}} macros; empty
  // (including on a query saved before this field existed) keeps the
  // built-in default — see seriesLabel in pkg/scom/performance.go.
  legendFormat?: string;
  // Adds a hidden duplicate of the value column, displayed as "value" in
  // every series so "Filter data by values" can target it — see
  // filterableValueField in pkg/scom/performance.go. Off by default.
  filterableValue?: boolean;
  // Native before/after comparisons for performance queries (see
  // pkg/scom/perfwindow.go). Each takes dashboard variables. Times are epoch
  // milliseconds (what a variable holding a time usually carries) or ISO 8601
  // with a time zone; blank (and any query saved before these existed) keeps
  // the whole dashboard range and one series per counter.
  // timeFrom/timeTo: this query reads only this part of the dashboard's range
  // (To is exclusive), e.g. server A until $cutover and server B from it.
  timeFrom?: string;
  timeTo?: string;
  // splitAt: comma-separated times, ascending, e.g. "$cutover,$cutover2". Each
  // series is cut into periods there, named by periodNames (comma-separated,
  // one more name than times; missing ones become "Period N").
  splitAt?: string;
  periodNames?: string;
  // Draws each window or period edge to edge with its own nearest sample, so
  // adjacent periods meet instead of leaving a gap one data interval wide
  // (only that gap: a sample further than one interval from the edge is left).
  extendToEdges?: boolean;
  // Ignores class/group/instances entirely and returns every alert in the
  // time range (still subject to severity/resolution state filters below).
  allAlerts?: boolean;
  severityFilter?: number[];
  resolutionStateFilter?: number[];
  alertSource?: AlertSource;
  alertTimeFilter?: AlertTimeFilter;
  propertyNames?: string[];
  healthMode?: HealthMode;
  // Prunes a health tree query down to monitors that are themselves
  // Warning/Critical, plus their ancestor chain back to the root — see
  // filterUnhealthyBranches in pkg/scom/healthtree.go. Ignored by every
  // other query type.
  unhealthyOnly?: boolean;
  // Colors health states, alert severities and priorities, and shows
  // maintenance mode as Yes/No, via value mappings — see colors.go. On for
  // new queries (DEFAULT_QUERY); unset on older ones, which stay uncolored
  // because a data source's mappings take priority over a panel's own.
  stateColors?: boolean;
}

export const DEFAULT_QUERY: Partial<MyQuery> = {
  queryType: 'performance',
  aggregation: 'auto',
  // 0 = New, one of SCOM's built-in resolution states (guaranteed present,
  // unlike custom ones). An alerts query with nothing scoped runs against
  // every alert in the management group, so this keeps a fresh query cheap
  // by default — broaden it by clearing the resolution state filter.
  resolutionStateFilter: [0],
  stateColors: true,
};

// What a dashboard variable lists: every class, every group, or the
// instances of one class or group. Each value's text is the name and its
// value the SCOM id, which is what the query editor's pickers store.
export type VariableQueryType = 'classes' | 'groups' | 'instances';

export interface SCOMVariableQuery extends DataQuery {
  type?: VariableQueryType;
  class?: ResourceRef;
  group?: ResourceRef;
  // Instances only: add each instance's path to its text, "C: (server01)",
  // since many share a name and a variable dropdown shows text only. Unset
  // (every variable saved before this option) keeps the plain name, because
  // text can be in panel titles (${var:text}) and regex filters. New variables
  // turn it on (VariableQueryEditor).
  showPath?: boolean;
}

// Severity is a fixed 3-value SCOM enum, unlike resolution state (see
// AlertFilters.tsx), which administrators can extend — so only this one is
// safe to hardcode.
export const ALERT_SEVERITY_OPTIONS = [
  { label: 'Information', value: 0 },
  { label: 'Warning', value: 1 },
  { label: 'Critical', value: 2 },
];
