import { DataSourceInstanceSettings } from '@grafana/data';

import { DataSource } from './datasource';
import { mockTemplateSrv, mockVariables } from './testing/templateSrv';
import { MyDataSourceOptions, MyQuery } from './types';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => mockTemplateSrv,
}));

const settings = {
  id: 1,
  uid: 'scom',
  type: 'scom-datasource',
  name: 'SCOM',
  access: 'proxy',
  readOnly: false,
  jsonData: {},
  meta: {},
} as unknown as DataSourceInstanceSettings<MyDataSourceOptions>;

beforeEach(() => {
  for (const key of Object.keys(mockVariables)) {
    delete mockVariables[key];
  }
  Object.assign(mockVariables, { servers: ['id-1', 'id-2'], class: 'class-id', legendHost: 'web' });
});

describe('DataSource', () => {
  const ds = new DataSource(settings);

  it('supports variables and annotations', () => {
    expect(ds.variables).toBeDefined();
    expect(ds.annotations).toBeDefined();
  });

  describe('applyTemplateVariables', () => {
    it('expands a multi-value instance variable and interpolates the class and legend', () => {
      const query: MyQuery = {
        refId: 'A',
        queryType: 'health',
        class: { value: '$class', label: '$class' },
        instances: [{ value: '$servers', label: '$servers' }],
        legendFormat: '{{counter}} on $legendHost',
      };
      const result = ds.applyTemplateVariables(query, {});
      expect(result.class).toEqual({ value: 'class-id', label: 'class-id' });
      expect(result.instances).toEqual([
        { value: 'id-1', label: 'id-1' },
        { value: 'id-2', label: 'id-2' },
      ]);
      // Grafana variables are interpolated; the plugin's own {{macros}} are left for the backend.
      expect(result.legendFormat).toBe('{{counter}} on web');
    });

    it('interpolates the time window and split fields', () => {
      Object.assign(mockVariables, {
        cutover: '1778977800000',
        cutover2: '1780187400000',
        cuts: ['1778977800000', '1780187400000'],
        names: ['Before', 'After'],
      });
      const query: MyQuery = {
        refId: 'A',
        queryType: 'performance',
        timeFrom: '${cutover}',
        timeTo: '$cutover2',
        splitAt: '$cutover,${cutover2}',
        periodNames: 'Old,$names',
      };
      const result = ds.applyTemplateVariables(query, {});
      expect(result.timeFrom).toBe('1778977800000');
      expect(result.timeTo).toBe('1780187400000');
      expect(result.splitAt).toBe('1778977800000,1780187400000');
      expect(result.periodNames).toBe('Old,Before,After');
      // a multi-value variable: a single time takes the first value, a list takes them all
      expect(ds.applyTemplateVariables({ ...query, timeFrom: '$cuts', splitAt: '$cuts' }, {})).toMatchObject({
        timeFrom: '1778977800000',
        splitAt: '1778977800000,1780187400000',
      });
      // an unknown variable is left as written, for the backend to name
      expect(ds.applyTemplateVariables({ ...query, timeTo: '$nope' }, {}).timeTo).toBe('$nope');
    });

    it('leaves a query without variables unchanged', () => {
      const query: MyQuery = {
        refId: 'A',
        queryType: 'performance',
        object: { value: 'Processor', label: 'Processor' },
        counterName: { value: '% Processor Time', label: '% Processor Time' },
        counters: [{ value: '12', label: '_Total' }],
      };
      expect(ds.applyTemplateVariables(query, {})).toEqual(query);
    });
  });

  describe('metricFindQuery', () => {
    const disks = [
      { value: 'id-1', label: 'C:', description: 'server01.example.test' },
      { value: 'id-2', label: 'C:', description: 'server02.example.test' },
      { value: 'id-3', label: 'server03.example.test' },
    ];

    it('adds each instance path to its text when showPath is on', async () => {
      jest.spyOn(ds, 'getResource').mockResolvedValueOnce(disks);
      const values = await ds.metricFindQuery({
        refId: 'V',
        type: 'instances',
        class: { value: 'c', label: 'c' },
        showPath: true,
      });
      expect(values).toEqual([
        { text: 'C: (server01.example.test)', value: 'id-1' },
        { text: 'C: (server02.example.test)', value: 'id-2' },
        { text: 'server03.example.test', value: 'id-3' },
      ]);
    });

    it('keeps plain names for a variable saved without showPath', async () => {
      jest.spyOn(ds, 'getResource').mockResolvedValueOnce(disks);
      const values = await ds.metricFindQuery({ refId: 'V', type: 'instances', class: { value: 'c', label: 'c' } });
      expect(values.map((v) => v.text)).toEqual(['C:', 'C:', 'server03.example.test']);
    });

    it('ignores showPath for classes and groups', async () => {
      jest.spyOn(ds, 'getResource').mockResolvedValueOnce([{ value: 'g', label: 'Group', description: 'Some.Type' }]);
      const values = await ds.metricFindQuery({ refId: 'V', type: 'groups', showPath: true });
      expect(values).toEqual([{ text: 'Group', value: 'g' }]);
    });
  });

  describe('getQueryDisplayText', () => {
    it('summarises a performance query', () => {
      const text = ds.getQueryDisplayText({
        refId: 'A',
        queryType: 'performance',
        class: { value: 'c', label: 'Windows Computer' },
        object: { value: 'Processor', label: 'Processor' },
        counterName: { value: '% Processor Time', label: '% Processor Time' },
        aggregation: 'hourly',
        statistic: 'max',
      });
      expect(text).toBe('Performance: Processor / % Processor Time · class Windows Computer · Hourly max');
    });

    it('mentions a time window and split', () => {
      const text = ds.getQueryDisplayText({
        refId: 'A',
        queryType: 'performance',
        object: { value: 'Processor', label: 'Processor' },
        counterName: { value: '% Processor Time', label: '% Processor Time' },
        aggregation: 'auto',
        timeFrom: '$cutover',
        splitAt: '$cutover2',
      });
      expect(text).toBe(
        'Performance: Processor / % Processor Time · Auto · window $cutover to end · split at $cutover2'
      );
    });

    it('summarises an alerts query', () => {
      const text = ds.getQueryDisplayText({
        refId: 'A',
        queryType: 'alerts',
        severityFilter: [2],
        alertTimeFilter: 'active',
      });
      expect(text).toBe('Alerts: all alerts · Critical · Operational, active in range');
    });
  });

  describe('filterQuery', () => {
    it('runs a health tree for exactly one instance', () => {
      expect(ds.filterQuery({ refId: 'A', queryType: 'health-tree', instances: [{ value: 'a', label: 'a' }] })).toBe(true);
      expect(ds.filterQuery({ refId: 'A', queryType: 'health-tree', instances: [] })).toBe(false);
    });
  });
});
