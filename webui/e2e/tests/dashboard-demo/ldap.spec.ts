import { test, expect } from '../models/fixture-website'
import { DashboardModel } from '../models/dashboard'
import { ProtocolMetricsModel, demoDashboardPath } from '../models/protocol-metrics'
import { getCellByColumnName } from '../helpers/table'
import { LdapRequestLogModel } from '../models/ldap'

test.use({ colorScheme: 'light' })
// reset storage state
test.use({ storageState: { cookies: [], origins: [] } });

test('Visit LDAP Testserver', async ({ page, baseURL }) => {
    // the log on the left of the service keeps the time and the duration in their columns only from 360 px
    await page.setViewportSize({ width: 1920, height: 1000 })
    if (baseURL === 'http://localhost:8080') {
        await page.goto('/dashboard')
    } else {
        await page.goto('/dashboard-demo')
    }

    await new DashboardModel(page).sidebar.getByRole('link', { name: 'HR Employee Directory' }).click();

    await test.step('Verify service info', async () => {

        const header = page.getByRole('region', { name: 'Service header' });
        await expect(header.getByTestId('service-name')).toHaveText('HR Employee Directory');
        await expect(header.getByTestId('service-type')).toHaveText('LDAP');

        const facts = page.getByRole('region', { name: 'Facts' });
        await expect(facts.getByLabel('Version')).toHaveText('1.0.0');
        await expect(facts.getByLabel('Contact')).not.toBeVisible();
        await expect(facts.getByLabel('Description')).toHaveText('LDAP server for internal employee contact information.');

    });

    await test.step('Verify Servers', async () => {

        await page.getByRole('tab', { name: 'Servers' }).click();
        const table = page.getByRole('table', { name: 'Servers' });
        const rows = table.locator('tbody tr');
        await expect(rows).toHaveCount(1);

        await expect(await getCellByColumnName(table, 'Address', rows.nth(0))).toHaveText(':8389');

    });

    await test.step('Verify Configs', async () => {

        await page.getByRole('tab', { name: 'Configs' }).click();
        const table = page.getByRole('table', { name: 'Configs' });
        await expect(await getCellByColumnName(table, 'URL')).toContainText('/ldap.yaml');
        await expect(await getCellByColumnName(table, 'Provider')).toHaveText('File');

    });

    await test.step('Verify Recent Requests', async () => {
        await page.getByRole('tab', { name: 'Requests' }).click();
        const log = new LdapRequestLogModel(page)
        // the left side of the service has room for the time, but not yet for the duration column (the rows below have it)
        await expect(log.table.getByRole('columnheader')).toHaveText(['Time', 'Request', 'Status'])

        // newest first; an Unbind has neither DN nor response
        const requests = [
            { operation: 'Unbind', dn: '', criteria: '', status: '-' },
            { operation: 'Search', dn: 'dc=hr,dc=example,dc=com', criteria: '(userAccountControl:1.2.840.113556.1.4.803:=512)', status: 'Success' },
            { operation: 'Delete', dn: 'uid=ctaylor,ou=people,dc=hr,dc=example,dc=com', criteria: '', status: 'Success' },
            { operation: 'ModifyDN', dn: 'uid=cbrown,ou=people,dc=hr,dc=example,dc=com', criteria: 'uid=ctaylor', status: 'Success' },
            { operation: 'Compare', dn: 'uid=bmiller,ou=people,dc=hr,dc=example,dc=com', criteria: 'telephoneNumber == +1 555 123 9876', status: 'CompareTrue' },
            { operation: 'Modify', dn: 'uid=bmiller,ou=people,dc=hr,dc=example,dc=com', criteria: 'add telephoneNumber', status: 'Success' },
            { operation: 'Add', dn: 'uid=cbrown,ou=people,dc=hr,dc=example,dc=com', criteria: '', status: 'Success' },
            { operation: 'Search', dn: 'dc=hr,dc=example,dc=com', criteria: '(memberOf=cn=Sales,ou=departments,dc=hr,dc=example,dc=com)', status: 'Success' },
            { operation: 'Search', dn: 'dc=hr,dc=example,dc=com', criteria: '(uid=ajohnson)', status: 'Success' },
            { operation: 'Bind', dn: 'dc=hr,dc=example,dc=com', criteria: '', status: 'Success' },
        ]
        await expect(log.rows).toHaveCount(requests.length)
        for (const [i, { operation, dn, criteria, status }] of requests.entries()) {
            const row = log.rows.nth(i)
            await expect(log.entry(row)).toContainText(operation)
            await expect(log.entry(row)).toContainText(dn)
            await expect(log.detail(row)).toHaveText(criteria)
            await expect(log.cellOf(row, 'status')).toHaveText(status)
            await expect(log.time(row)).not.toBeEmpty()
            await expect(log.cellOf(row, 'duration')).not.toBeEmpty()
        }
    });
});

test('Metric tiles of the ldap page', async ({ page, baseURL }) => {
    await page.goto(`${demoDashboardPath(baseURL)}/ldap`)
    const { count, second, last } = new ProtocolMetricsModel(page, 'ldap')

    await expect(count.value).toHaveText('10')
    await expect(second.value).toHaveText('0')
    // the recording is renewed on every build, so only the format of the time is fixed
    await expect(last.value).toHaveText(/ ago$/)
    await expect(last.additional).toHaveText(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
})
