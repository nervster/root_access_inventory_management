// Receive a batch of 3 Monstera deliciosa from the phone layout, then confirm the batch and its
// plants through a second view (the API) so the proof isn't just the success screen.
// Run: VERIFY_RUN=<id> .claude/skills/verify-plant-stock/bin/verify browser .claude/skills/verify-plant-stock/drives/receive-batch.mjs
export default async ({ page, app, orgId, shot, snapshot, assert, api, sql }) => {
  await page.goto(`${app}/orgs/${orgId}/batches/new`)
  await page.getByRole('heading', { name: 'Receive a batch' }).waitFor()

  await page.getByPlaceholder('Search plant names').fill('deliciosa')
  await page.getByRole('button', { name: /Monstera deliciosa/ }).first().click()
  await page.getByLabel('How many plants').fill('3')
  await page.getByLabel('From (lab or seller)').fill('Verify Lab')
  await shot('form-filled')

  await page.getByRole('button', { name: 'Receive 3 plants' }).click()
  await page.waitForURL(/\/batches\/\d+\?received=1$/)
  await page.getByText('Received 3 plants.').waitFor()
  await shot('batch-received')
  await snapshot('batch-received')

  const batchId = Number(page.url().match(/batches\/(\d+)/)[1])
  const batch = await api('GET', `/api/orgs/${orgId}/batches/${batchId}`)
  assert(batch.status === 200, `GET batch ${batchId} returns 200`)
  const body = JSON.stringify(batch.body)
  assert(body.includes('Monstera deliciosa'), 'stored batch is Monstera deliciosa')
  assert(body.includes('Verify Lab'), 'stored batch source is Verify Lab')
  const plants = await api('GET', `/api/orgs/${orgId}/plants?batchId=${batchId}`)
  const list = Array.isArray(plants.body) ? plants.body : plants.body?.plants ?? []
  assert(list.length === 3, `batch has 3 plants with barcodes (got ${list.length})`)

  // History is written by triggers, with the person copied by name.
  const events = sql(`SELECT count(*) FROM plant_events e JOIN plants p ON p.id = e.plant_id
    WHERE p.batch_id = ${batchId} AND e.type = 'received' AND e.changed_by_name = 'Plant Stock Verify'`)
  assert(events[0][0] === '3', `3 'received' history events by Plant Stock Verify (got ${events[0][0]})`)
}
