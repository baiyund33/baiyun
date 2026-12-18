module.exports = (check) => {
  const offset = check ? Number(process.env.MARKET_CHECK_PORT_OFFSET ?? 10000) : 0;
  if (check && (!Number.isInteger(offset) || offset < 1 || offset > 36641)) {
    throw new Error("MARKET_CHECK_PORT_OFFSET 必须是 1 至 36641 的整数");
  }
  return {
    market: 3010 + offset,
    pg: 25471 + offset,
    mongo: 27081 + offset,
    userRpc: 28080 + offset,
    socialRpc: 28081 + offset,
    imRpc: 28082 + offset,
    accountRpc: 28083 + offset,
    promoRpc: 28084 + offset,
    tradeRpc: 28085 + offset,
    user: 28888 + offset,
    social: 28889 + offset,
    ws: 28890 + offset,
    im: 28891 + offset,
    account: 28892 + offset,
    promo: 28893 + offset,
    trade: 28894 + offset,
  };
};
