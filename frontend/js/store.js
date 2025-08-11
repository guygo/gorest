// Fetch menu items from backend API
import { createIDB } from "./idb-utils.js";
const ADDRESS_STORAGE_KEY = "rest_last_address";
const db = createIDB({
  name: "rest-db",
  version: 2,
  stores: [
    {
      name: "items",
      keyPath: "id",
      indexes: [{ name: "byCategory", keyPath: "category" }],
    },
  ],
  onUpgrade: (db, event) => {
    // additional migration steps if needed (rare cases)
    console.log("upgrading", event.oldVersion, "->", event.newVersion);
    // example: transfer data, backfill fields, etc.
  },
});

$(document).ready(function () {
  // Pre-populate address from localStorage
  const $address = $("#order-address");
  const savedAddress = localStorage.getItem(ADDRESS_STORAGE_KEY);
  if (savedAddress) {
    $address.val(savedAddress);
  }

  // 2a) Pretty link target
  $("#view-order-btn").attr("href", `/restify/tracker.html`);

  // 2b) Persist lightweight memory for cross-page use
  sessionStorage.setItem("lastOrderId", "");
  // Save address on change so it's remembered for next time
  $address.on("input", () => {
    const val = $address.val().trim();
    if (val) {
      localStorage.setItem(ADDRESS_STORAGE_KEY, val);
      $("#address-error").hide();
    } else {
      // don't remove it yet; hide error only
    }
  });
  updateCartCount();
  $.getJSON("/api/menu", function (data) {
    const $menuList = $("#menu-list");
    $menuList.empty();
    if (data.length === 0) {
      $menuList.append("<p>No menu items available.</p>");
      return;
    }
    data.forEach((item) => {
      let imgHtml = item.dish.imagePath
        ? `<img src="/api/images/${item.dish.imagePath}" alt="${item.name}" class="menu-item-image"/>`
        : `<div style="background:#eee;width:100%;height:150px;line-height:150px;">No Image</div>`;
      const $el = $(`
    <div class="menu-item">
      ${imgHtml}
      <div class="menu-item-details">
        <h3>${item.dish.name}</h3>
        <p>${item.dish.description || ""}</p>
        <p class="price">$${item.dish.price}</p>
        <small>Category: ${
          item.category ? item.category.name : "Uncategorized"
        }</small>
      </div>
    </div>
  `);

      $el.on("dblclick", () => OnItemClick(item));
      $menuList.append($el);
    });
  });
  async function updateCartCount() {
    try {
      const items = await db.getAll("items"); // get all cart items
      const totalQty = items.reduce((sum, item) => sum + (item.qty || 1), 0);

      const $count = document.getElementById("cart-count");
      if (totalQty > 0) {
        $count.textContent = totalQty;
        $count.style.display = "inline-block";
      } else {
        $count.style.display = "none";
      }
    } catch (err) {
      console.error("Failed to update cart count:", err);
    }
  }

  function OnItemClick(item) {
    db.get("items", item.dish.id ? item.dish.id : 0).then((foundItem) => {
      if (foundItem) {
        console.log("Item already exists in IndexedDB:", foundItem);
        foundItem.qty = (foundItem.qty || 1) + 1;
        db.put("items", {
          ...foundItem,
        });
        updateCartCount();
        return;
      }

      const tx = db.put("items", {
        id: item.dish.id,
        name: item.name,
        price: item.dish.price,
        qty: 1,
        img: item.dish.imagePath ? `/api/images/${item.dish.imagePath}` : null,
        category: item.category ? item.category.name : "Uncategorized",
      });

      tx.then(async () => {
        console.log("Item stored in IndexedDB:", item);

        await updateCartCount();
      }).catch((err) => {
        console.error("Failed to store item in IndexedDB:", err);
      });
    });
  }
  function updateCartModal() {
    return db
      .getAll("items")
      .then((items) => {
        const $list = $("#cart-items-list");
        $list.empty();
        let totalPrice = 0.0;
        if (!items.length) {
          $list.append("<li>Your cart is empty.</li>");
        } else {
          items.forEach((item) => {
            const price = item.price;
            $list.append(
              `<li><img src="${item.img || "/restify/img/no-image.png"}" />
               <div class="item-info"><div>${item.name}</div>
               <div> Qty: ${item.qty || 1} </div>
               <div class="cart-item-price" >$${price}</div></div></li>`
            );
            totalPrice += price * (item.qty || 1);
          });
        }
        $("#total-price").text(`Total: $${totalPrice.toFixed(2)}`);
      })
      .catch((err) => {
        console.error("Failed to update cart modal:", err);
      });
  }

  // show modal on cart icon click
  $("#cart-icon").on("click", async () => {
    await updateCartModal();
    // populate address field from storage (again, in case changed elsewhere)
    const saved = localStorage.getItem(ADDRESS_STORAGE_KEY);
    if (saved) $("#order-address").val(saved);

    $("#cart-modal").fadeIn(200);
  });

  // close modal when clicking X
  $("#cart-modal .close").on("click", () => {
    $("#cart-modal").fadeOut(200);
  });

  // close modal when clicking outside content
  $(window).on("click", (e) => {
    if ($(e.target).is("#cart-modal")) {
      $("#cart-modal").fadeOut(200);
    }
  });
  // checkout handler - updated
  $("#checkout-btn").on("click", async () => {
    // read items and address
    const items = await db.getAll("items");
    if (items.length === 0) {
      alert("Your cart is empty.");
      return;
    }

    const address = $("#order-address").val().trim();
    alert(address);
    if (!address) {
      $("#address-error").show();
      $("#order-address").focus();
      return;
    }

    // prepare items map
    const orderItems = {};
    items.forEach((item) => {
      orderItems[item.id] = item.qty || 1;
    });

    // disable checkout to prevent double-click
    const $checkout = $("#checkout-btn");
    $checkout.prop("disabled", true).text("Placing order...");

    const reqBody = { items: orderItems, address };

    $.ajax({
      url: "/api/orders",
      method: "POST",
      contentType: "application/json",
      data: JSON.stringify(reqBody),
      success: async (resp) => {
        // keep address in localStorage so user doesn't need to re-enter
        localStorage.setItem(ADDRESS_STORAGE_KEY, address);
       
        sessionStorage.setItem("lastOrderId", resp);
        await db.clear("items");
        await updateCartCount();
        await updateCartModal();
        $("#cart-modal").fadeOut(200);
        console.dir(resp);
      },
      error: (err) => {
        console.error("Failed to place order:", err);
        alert("Failed to place order. Please try again.");
      },
      complete: () => {
        $checkout.prop("disabled", false).text("Checkout");
      },
    });
  });
});
