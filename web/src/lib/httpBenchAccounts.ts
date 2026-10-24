// 只提取账号，不保留导入文件中的密码、令牌或其他字段。
export const DEFAULT_HTTP_ACCOUNT_TEXT = Array.from({ length: 100 }, (_, i) => `wsbench${String(i + 1).padStart(4, '0')}`).join('\n');

export function parseHTTPAccounts(text: string): string[] {
  const raw = text.trim().replace(/^\uFEFF/, '');
  if (!raw) return [];
  let entries: unknown[];
  if (raw.startsWith('{') || raw.startsWith('[')) {
    let parsed: unknown;
    try { parsed = JSON.parse(raw); } catch { throw Error('JSON格式无效，请导入账号数组或WS压测账号清单'); }
    entries = Array.isArray(parsed) ? parsed : (parsed && typeof parsed === 'object' && 'accounts' in parsed && Array.isArray(parsed.accounts) ? parsed.accounts : []);
    if (!entries.length) throw Error('清单没有账号；支持字符串数组或含accounts数组的WS清单');
  } else {
    entries = raw.split(/[,，\s]+/).filter(Boolean);
  }
  if (entries.length > 10000) throw Error('单轮最多10000个账号');
  const phones = entries.map(value => typeof value === 'string' ? value : (value && typeof value === 'object' && 'phone' in value ? value.phone : undefined));
  if (phones.some(value => typeof value !== 'string' || !value || value.length > 20 || /\s/.test(value))) {
    throw Error('账号必须是1至20字符的字符串；JSON中的数字账号请加引号');
  }
  const result = phones as string[];
  if (new Set(result).size !== result.length) throw Error('列表存在重复账号，请去重后再开始');
  return result;
}
