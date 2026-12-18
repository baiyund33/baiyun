module.exports = async function chooseMarketSection(page, name) {
  await page.getByRole("button", { name: "打开导航", exact: true }).click();
  await page.getByRole("dialog", { name: "站点导航", exact: true })
    .getByRole("button", { name, exact: true }).click();
};
