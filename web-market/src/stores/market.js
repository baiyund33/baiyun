import { reactive, ref, shallowRef } from "vue";
import { defineStore } from "pinia";
import { getSavedSession, request } from "../../../web/src/api/auth.ts";

const paths = ["/game-account-info/list", "/game-account-info/my", "/remark/my"];
const pageSize = 12;
const defaults = {
  accountDesc: "",
  gameCategory: "",
  beginPrice: "",
  endPrice: "",
  sortBy: "",
  isAsc: false,
};

export const useSessionStore = defineStore("session", () => {
  const session = shallowRef(getSavedSession());
  function refresh() {
    const previous = session.value;
    session.value = getSavedSession();
    return previous;
  }
  return { session, refresh };
});

export const useCatalogStore = defineStore("catalog", () => {
  const tab = ref(0);
  const page = ref(1);
  const rows = ref([]);
  const total = ref(0);
  const more = ref(false);
  const lastPage = ref(1);
  const loading = ref(false);
  const listError = ref("");
  const marketHasListings = ref(null);
  const appliedFilter = ref({ ...defaults });
  const filter = reactive({ ...defaults });
  let sequence = 0;

  function resetFilters() {
    Object.assign(filter, defaults);
  }

  function applyCategory(gameCategory) {
    filter.gameCategory = gameCategory;
    appliedFilter.value = { ...appliedFilter.value, gameCategory };
  }

  function removeFilter(key) {
    if (!Object.hasOwn(defaults, key) || key === "isAsc") return;
    Object.assign(filter, appliedFilter.value, { [key]: defaults[key] });
    if (key === "sortBy") filter.isAsc = defaults.isAsc;
  }

  async function fetchPage(section = tab.value, number = 1, applyDraft = true) {
    // 输入或切换栏目时，以最近一次发出的请求为准。
    const ticket = ++sequence;
    tab.value = section;
    page.value = number;
    rows.value = [];
    more.value = false;
    lastPage.value = number;
    total.value = 0;
    listError.value = "";
    loading.value = true;
    if (!section && applyDraft) {
      appliedFilter.value = {
        ...filter,
        accountDesc: filter.accountDesc.trim(),
        gameCategory: filter.gameCategory.trim(),
        beginPrice: filter.beginPrice.trim(),
        endPrice: filter.endPrice.trim(),
      };
    }
    const params = new URLSearchParams({
      pageNo: number,
      pageSize,
      ...(section ? {} : appliedFilter.value),
    });
    const { accountDesc, gameCategory, beginPrice, endPrice } = appliedFilter.value;
    const isUnfilteredMarket = !section && !accountDesc && !gameCategory && !beginPrice && !endPrice;
    try {
      const result = await request(
        paths[section] + "?" + params, {}, section !== 0, "/api",
      );
      if (ticket !== sequence) return;
      rows.value = section ? result : result.list ?? [];
      total.value = section ? rows.value.length : result.total;
      if (isUnfilteredMarket) marketHasListings.value = total.value > 0;
      more.value = section ? rows.value.length === pageSize : number < result.pages;
      lastPage.value = section ? number + Number(more.value) : Math.max(number, result.pages || 1);
      return true;
    } catch (error) {
      if (ticket === sequence) {
        listError.value = error.code === 401
          ? "登录已失效，请重新登录。"
          : "暂时无法加载商品。请检查网络，然后重新加载。";
        return false;
      }
    } finally {
      if (ticket === sequence) loading.value = false;
    }
  }

  return {
    tab, page, rows, total, more, lastPage, loading, listError, marketHasListings, appliedFilter,
    filter, resetFilters, applyCategory, removeFilter, fetchPage,
  };
});
