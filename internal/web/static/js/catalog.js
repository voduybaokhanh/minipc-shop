// Loads the product list once and shares it through the store.
import { getProducts as fetchProducts } from './api.js';
import { getProducts, setProducts } from './store.js';

let inflight = null;

export function loadProducts({ force = false } = {}) {
  if (!force && getProducts().length) return Promise.resolve(getProducts());
  if (!inflight) {
    inflight = fetchProducts({ limit: 50, offset: 0 })
      .then((list) => {
        setProducts(Array.isArray(list) ? list : []);
        return getProducts();
      })
      .finally(() => {
        inflight = null;
      });
  }
  return inflight;
}

// The seeded product with 5 units, used for the Saga failure demo.
export const OUT_OF_STOCK_ID = 'mp-020';
export const OUT_OF_STOCK_QTY = 6;
export const LOW_STOCK_UNITS = 5;
