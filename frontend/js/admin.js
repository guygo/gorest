$(function () {
  // Helper: show error
  function showError(container, msg) {
    container.text(msg).show();
    setTimeout(() => container.fadeOut(), 4000);
  }
  function uploadImage(resp) {
    // If image selected, upload it for the new dish
    const fileInput = $("#menu-image")[0];
    if (fileInput && fileInput.files.length > 0 && resp.dishID) {
      const formData = new FormData();
      formData.append("image", fileInput.files[0]);
      formData.append("dish_id", resp.dishID);
      $.ajax({
        url: `/api/admin/menu/${resp.menuItem.id}/upload-image`,
        method: "POST",
        data: formData,
        processData: false,
        contentType: false,
        success: () => {
          $("#menu-form")[0].reset();
          $("#menu-id").val("");
          loadMenuItems();
        },
        error: () => alert("Failed to upload image"),
      });
    } else {
      $("#menu-form")[0].reset();
      $("#menu-id").val("");
      loadMenuItems();
    }
  }
  // Login
  $("#login-form").submit(function (e) {
    e.preventDefault();
    $.ajax({
      url: "/api/admin/login",
      method: "POST",
      contentType: "application/json",
      data: JSON.stringify({
        username: $("#username").val(),
        password: $("#password").val(),
      }),
      success: () => {
        $("#login-section").hide();
        loadAdminData();
        $("#admin-dashboard").show();
      },
      error: (xhr) => {
        showError($("#login-error"), xhr.responseJSON?.error || "Login failed");
      },
    });
  });

  $("#change-password-form").submit(function (e) {
    e.preventDefault();
    const current = $("#current-password").val();
    const newPassword = $("#new-password").val();
    const confirmNew = $("#confirm-new-password").val();
    if (newPassword !== confirmNew) {
      showError($("#change-password-error"), "New passwords do not match");
      return;
    }
    $.ajax({
      url: "/api/admin/change-password",
      method: "POST",
      contentType: "application/json",
      data: JSON.stringify({
        current: current,
        new: newPassword,
      }),
      success: () => {
        $("#change-password-section").hide();
        $("#admin-dashboard").show();
        alert("Password changed successfully");
      },
      error: (xhr) => {
        showError(
          $("#change-password-error"),
          xhr.responseJSON?.error || "Failed to change password"
        );
      },
    });
  });

  // Logout
  $("#logout-btn").click(() => {
    $.post("/api/admin/logout", () => {
      $("#admin-dashboard").hide();
      $("#login-section").show();
    });
  });
  $("#change-password-btn").click(() => {
    $("#admin-dashboard").hide();
    $("#change-password-section").show();
  });

  function loadAdminData() {
    fetchRevenue();
    loadCategories();
    loadMenuItems();
  }

  // Revenue
  $("#fetch-revenue").click(fetchRevenue);

  function fetchRevenue() {
    let from = $("#from-date").val();
    let to = $("#to-date").val();
    let q = $.param({ from, to });
    $.getJSON("/api/admin/revenue?" + q, (data) => {
      $("#revenue-result").html(
        `<p>Total revenue from <b>${from || "start"}</b> to <b>${
          to || "now"
        }</b>: <strong>$${data.total}</strong></p>`
      );
    }).fail(() => {
      $("#revenue-result").text("Failed to load revenue data.");
    });
  }

  // Categories
  function loadCategories() {
    $.getJSON("/api/admin/categories", (cats) => {
      let list = $("#categories-list");
      list.empty();
      cats.forEach((c) => {
        list.append(
          `<li>${c.name} <button class="del-cat" data-id="${c.id}">Delete</button></li>`
        );
      });
    });
  }

  $("#add-category-btn").click(() => {
    let name = $("#new-category-name").val();
    if (!name) return;
    $.ajax({
      url: "/api/admin/categories",
      method: "POST",
      contentType: "application/json",
      data: JSON.stringify({ name }),
      success: () => {
        $("#new-category-name").val("");
        loadCategories();
        loadMenuCategories();
      },
      error: () => alert("Failed to add category"),
    });
  });

  $("#categories-list").on("click", ".del-cat", function () {
    const id = $(this).data("id");
    if (!confirm("Delete this category?")) return;
    $.ajax({
      url: "/api/admin/categories/" + id,
      method: "DELETE",
      success: () => loadCategories(),
      error: () => alert("Failed to delete category"),
    });
  });

  // Menu
  function loadMenuItems() {
    $.getJSON("/api/admin/menu", (items) => {
      let list = $("#menu-list");
      list.empty();
      items.forEach((item) => {
        list.append(
          `<li data-id="${item.id}">
             <span class="menu-name"><b>${item.name}</b></span>
             <span class="menu-meta"> ($${item.dish.price}) 
            [${item.active ? "Active" : "Inactive"}]  </span>
            <span class="menu-actions">
            <button class="edit-menu">Edit</button>
            <button class="del-menu">Delete</button></span>
          </li>`
        );
      });
      loadMenuCategories(); // refresh categories in dropdown
    });
  }

  function loadMenuCategories() {
    $.getJSON("/api/admin/categories", (cats) => {
      let select = $("#menu-category");
      select.empty();
      select.append('<option value="">(No category)</option>');
      cats.forEach((c) =>
        select.append(`<option value="${c.id}">${c.name}</option>`)
      );
    });
  }

  // Edit menu item
  $("#menu-list").on("click", ".edit-menu", function () {
    const id = $(this).parent().parent().data("id");
    $.getJSON("/api/admin/menu/" + id, (item) => {
      $("#menu-id").val(item.id);
      $("#menu-name").val(item.name);
      $("#menu-desc").val(item.dish.description);
      $("#menu-price").val(item.dish.price);
      $("#menu-active").prop("checked", item.active);
      $("#menu-category").val(item.categoryId || "");
    });
  });

  // Delete menu item
  $("#menu-list").on("click", ".del-menu", function () {
    const id = $(this).parent().parent().data("id");
    if (!confirm("Delete this menu item?")) return;
    $.ajax({
      url: "/api/admin/menu/" + id,
      method: "DELETE",
      success: () => loadMenuItems(),
      error: () => alert("Failed to delete menu item"),
    });
  });

  // Add/Edit menu item form
  $("#menu-form").submit(function (e) {
    e.preventDefault();
    const id = $("#menu-id").val();
    // Compose payload for new menu item (with dish)
    const catVal = $("#menu-category").val(); // this is a string or null/""
    const payload = {
      name: $("#menu-name").val(),
      active: $("#menu-active").is(":checked"),
      categoryID: catVal ? parseInt(catVal) : null,
      dish: {
        name: $("#menu-name").val(),
        description: $("#menu-desc").val(),
        price: parseFloat($("#menu-price").val()),
      },
    };
    let method = id ? "PUT" : "POST";
    let url = "/api/admin/menu" + (id ? "/" + id : "");
    // Only support new item creation for now (POST)
    if (!id) {
      $.ajax({
        url,
        method,
        contentType: "application/json",
        data: JSON.stringify(payload),
        success: function (resp) {
          uploadImage(resp); // handle image upload after creation
        },
        error: () => alert("Failed to save menu item"),
      });
    } else {
      // For update, keep old logic (can be improved to support dish update)
      const catVal = $("#menu-category").val(); // this is a string or null/""

      const updatePayload = {
        name: $("#menu-name").val(),
        active: $("#menu-active").is(":checked"),
        dish: {
          name: $("#menu-name").val(),
          description: $("#menu-desc").val(),
          price: parseFloat($("#menu-price").val()),
        },
        categoryID: catVal ? parseInt(catVal, 10) : null,
      };
      $.ajax({
        url,
        method,
        contentType: "application/json",
        data: JSON.stringify(updatePayload),
        success: (resp) => {
          uploadImage(resp); // handle image upload after update
          $("#menu-form")[0].reset();
          $("#menu-id").val("");
          loadMenuItems();
        },
        error: () => alert("Failed to update menu item"),
      });
    }
  });

  $("#menu-cancel-btn").click(() => {
    $("#menu-form")[0].reset();
    $("#menu-id").val("");
  });

  // On page load, try to check if already logged in
  $.getJSON("/api/admin/me")
    .done(() => {
      $("#login-section").hide();
      loadAdminData();
      $("#admin-dashboard").show();
    })
    .fail(() => {
      $("#login-section").show();
      $("#admin-dashboard").hide();
    });
});
