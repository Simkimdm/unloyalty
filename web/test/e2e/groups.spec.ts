import { addManualCard, expect, signIn, syncBadge, test, type Account } from './fixtures';

/** Register a second account directly against the API (registration is open on the e2e server). */
async function registerOther(page: import('@playwright/test').Page): Promise<Account> {
  const account: Account = { username: `other-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`, password: 'correct horse battery' };
  const res = await page.request.post('/api/auth/register', { data: account });
  expect(res.status(), await res.text()).toBe(201);
  return account;
}

test('groups: create, assign a card, filter the wallet, sync to another device', async ({ page, newDevice, account }) => {
  await signIn(page, account);

  await page.goto('/groups');
  await page.getByLabel('Name').fill('Shops');
  await page.getByRole('button', { name: 'Add group' }).click();
  await expect(page.locator('.rows')).toContainText('Shops');

  await addManualCard(page, { name: 'Corner Shop', value: '5901234123457', format: 'ean13' });
  await page.getByRole('link', { name: 'Edit card' }).click();
  await page.getByLabel('Group').selectOption({ label: 'Shops' });
  await page.getByRole('button', { name: 'Save changes' }).click();
  await page.getByRole('link', { name: 'Close' }).click();
  await addManualCard(page, { name: 'Gym', value: 'GYM-7' });

  await page.goto('/');
  await expect(syncBadge(page)).toHaveText('Synced');
  await page.getByRole('button', { name: 'Shops', exact: true }).click();
  await expect(page.getByRole('link', { name: 'Corner Shop' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Gym' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Ungrouped', exact: true }).click();
  await expect(page.getByRole('link', { name: 'Gym' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Corner Shop' })).toHaveCount(0);

  // The group and the assignment sync to a second device of the same account.
  const other = await newDevice();
  await signIn(other, account);
  await other.goto('/');
  await other.getByRole('button', { name: 'Shops', exact: true }).click();
  await expect(other.getByRole('link', { name: 'Corner Shop' })).toBeVisible();
});

test('sharing a group copies the group and its cards into another account', async ({ page, newDevice, account }) => {
  const otherAccount = await registerOther(page);
  await signIn(page, account);

  await page.goto('/groups');
  await page.getByLabel('Name').fill('Shops');
  await page.getByRole('button', { name: 'Add group' }).click();
  // Wait until the group is actually committed to IndexedDB before navigating away.
  await expect(page.locator('.rows')).toContainText('Shops');
  await addManualCard(page, { name: 'Corner Shop', value: '5901234123457', format: 'ean13' });
  await page.getByRole('link', { name: 'Edit card' }).click();
  await page.getByLabel('Group').selectOption({ label: 'Shops' });
  await page.getByRole('button', { name: 'Save changes' }).click();
  await page.getByRole('link', { name: 'Close' }).click();
  await addManualCard(page, { name: 'Ungrouped card', value: 'OTHER-1' });

  // The share endpoint reads the server's copy, so wait until everything is synced.
  await page.goto('/');
  await expect(syncBadge(page)).toHaveText('Synced');

  await page.goto('/groups');
  await page.getByRole('button', { name: 'Share…' }).click();
  await page.getByLabel('Username to share with').fill(otherAccount.username);
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('1 card copied to their wallet');

  // The other account gets the group and only the grouped card.
  const other = await newDevice();
  await signIn(other, otherAccount);
  await other.goto('/');
  await expect(other.getByRole('link', { name: 'Ungrouped card' })).toHaveCount(0);
  await other.getByRole('button', { name: 'Shops', exact: true }).click();
  await expect(other.getByRole('link', { name: 'Corner Shop' })).toBeVisible();
  await other.getByRole('link', { name: 'Corner Shop' }).click();
  await expect(other.locator('.barcode-text')).toHaveText('5901234123457');
});

test('sharing with an unknown user shows the server error', async ({ page, account }) => {
  await signIn(page, account);
  await page.goto('/groups');
  await page.getByLabel('Name').fill('Shops');
  await page.getByRole('button', { name: 'Add group' }).click();
  await expect(page.locator('.rows')).toContainText('Shops');
  await page.getByRole('button', { name: 'Share…' }).click();
  await page.getByLabel('Username to share with').fill('no-such-user');
  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('No such group or user');
});
