// idb-utils.js
// Minimal, promise-based IndexedDB utilities for generic data stores.
// Usage: const db = createIDB({ name: 'app-db', version: 1, stores: [...] });
// then await db.put('todos', { id: '1', text: 'hello' });

export function createIDB({ name = 'db', version = 1, stores = [], onUpgrade } = {}) {
  if (!name) throw new Error('Database name required');

  // cache the opened DB
  let _dbPromise = null;

  function openDB() {
    if (_dbPromise) return _dbPromise;

    _dbPromise = new Promise((resolve, reject) => {
      const req = indexedDB.open(name, version);

      req.onupgradeneeded = (event) => {
        const db = req.result;
        // create missing object stores and indexes according to provided "stores" config
        for (const s of stores) {
          if (!db.objectStoreNames.contains(s.name)) {
            const store = db.createObjectStore(s.name, { keyPath: s.keyPath, autoIncrement: !!s.autoIncrement });
            if (Array.isArray(s.indexes)) {
              for (const idx of s.indexes) {
                // index: { name, keyPath, options }
                store.createIndex(idx.name, idx.keyPath, idx.options || { unique: !!idx.unique });
              }
            }
          } else {
            // if store exists, still allow creating indexes that don't exist (upgrade only)
            const store = req.transaction.objectStore(s.name);
            if (Array.isArray(s.indexes)) {
              for (const idx of s.indexes) {
                if (!store.indexNames.contains(idx.name)) {
                  store.createIndex(idx.name, idx.keyPath, idx.options || { unique: !!idx.unique });
                }
              }
            }
          }
        }

        // optional user-supplied upgrade callback (for complex migrations)
        if (typeof onUpgrade === 'function') {
          try {
            onUpgrade(db, event);
          } catch (err) {
            console.warn('onUpgrade hook threw', err);
          }
        }
      };

      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
      req.onblocked = () => console.warn('Database open blocked; close other tabs?');
    });

    return _dbPromise;
  }

  // helper to run a transaction and return a promise for its completion
  async function withTxn(storeNames, mode, fn) {
    const db = await openDB();
    return new Promise((resolve, reject) => {
      const tx = db.transaction(storeNames, mode);
      const stores = storeNames.reduce((acc, s) => {
        acc[s] = tx.objectStore(s);
        return acc;
      }, {});
      let result;
      try {
        result = fn(stores, tx);
      } catch (err) {
        reject(err);
      }

      tx.oncomplete = () => resolve(result);
      tx.onabort = tx.onerror = () => {
        reject(tx.error || new Error('Transaction failed'));
      };
    });
  }

  // simple helpers
  return {
    // ensure DB open (useful for migrations) - returns IDBDatabase
    open: openDB,

    // get a single object by key
    async get(storeName, key) {
      return withTxn([storeName], 'readonly', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].get(key);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // get all objects (optionally with query and count limit)
    async getAll(storeName, { query = null, count = null } = {}) {
      return withTxn([storeName], 'readonly', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].getAll(query, count);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // put (insert or update) a single object
    async put(storeName, value) {
      return withTxn([storeName], 'readwrite', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].put(value);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // add (insert) - fails if key exists (useful when you want to ensure no overwrite)
    async add(storeName, value) {
      return withTxn([storeName], 'readwrite', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].add(value);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // bulk put (array of objects) — faster than sequential put because reuses one txn
    async bulkPut(storeName, values = []) {
      if (!Array.isArray(values)) throw new Error('values must be array');
      return withTxn([storeName], 'readwrite', (stores) => {
        for (const v of values) stores[storeName].put(v);
        // result is not used; transaction completion resolves
        return values.length;
      });
    },

    // delete by key
    async delete(storeName, key) {
      return withTxn([storeName], 'readwrite', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].delete(key);
          req.onsuccess = () => res(true);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // clear the whole object store
    async clear(storeName) {
      return withTxn([storeName], 'readwrite', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].clear();
          req.onsuccess = () => res(true);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // count items in store (optionally by range/query)
    async count(storeName, query = null) {
      return withTxn([storeName], 'readonly', (stores) => {
        return new Promise((res, rej) => {
          const req = stores[storeName].count(query);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // query by index (getAll via index, or get first)
    // opts: { index: 'byDate', query: IDBKeyRange or simple key, direction: 'next'|'nextunique'|'prev'|'prevunique', limit }
    async getByIndex(storeName, { index, query = null, direction = 'next', limit = null } = {}) {
      if (!index) throw new Error('index required');
      return withTxn([storeName], 'readonly', (stores) => {
        return new Promise((res, rej) => {
          const store = stores[storeName];
          const idx = store.index(index);
          const req = idx.getAll(query, limit);
          req.onsuccess = () => res(req.result);
          req.onerror = () => rej(req.error);
        });
      });
    },

    // iterate cursor over a store (or index). callback receives (value, cursor) and may return false to stop early.
    // opts: { index, range, direction }
    async iterate(storeName, cb, { index = null, range = null, direction = 'next' } = {}) {
      return withTxn([storeName], 'readonly', (stores) => {
        return new Promise((res, rej) => {
          const store = stores[storeName];
          const source = index ? store.index(index) : store;
          const req = source.openCursor(range, direction);
          req.onsuccess = (e) => {
            const cursor = e.target.result;
            if (!cursor) return res(); // finished
            try {
              const cont = cb(cursor.value, cursor);
              if (cont === false) return res(); // stop early
              cursor.continue();
            } catch (err) {
              rej(err);
            }
          };
          req.onerror = () => rej(req.error);
        });
      });
    },

    // run a custom transaction (gives raw objectStores and the tx to the callback)
    async transaction(storeNames = [], mode = 'readwrite', fn) {
      if (!Array.isArray(storeNames) || storeNames.length === 0) {
        throw new Error('transaction needs at least one store name');
      }
      return withTxn(storeNames, mode, (stores, tx) => fn(stores, tx));
    },

    // close DB and reset cache (useful for tests or re-opening with new version)
    async close() {
      if (!_dbPromise) return;
      const db = await _dbPromise;
      db.close();
      _dbPromise = null;
    },

    // delete database entirely
    async deleteDB() {
      await this.close();
      return new Promise((resolve, reject) => {
        const del = indexedDB.deleteDatabase(name);
        del.onsuccess = () => resolve(true);
        del.onerror = () => reject(del.error);
        del.onblocked = () => console.warn('deleteDB blocked; close other tabs?');
      });
    },
  };
}
