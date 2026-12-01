// Export and import of files on the pages: the "Export to Excel (CSV)" button, and
// reading a CSV file that the office chose for the import. The look comes from the
// shared classes (.button, .card); css/files.css has the few rules of its own.

const Files = {
  // The server takes at most 1 MB in one request; 500 rows of people are far less.
  maxImportBytes: 1024 * 1024,

  // exportButton is the button that downloads a CSV file for Excel.
  exportButton(id) {
    return `<button type="button" class="button export-button no-print" id="${UI.esc(id)}">${UI.icon("download")}${UI.esc(t("Export to Excel (CSV)"))}</button>`;
  },

  // connectExport makes the button download the file. The button waits while the
  // server makes the file, so a double click does not download it twice.
  connectExport(container, id, download) {
    const button = container.querySelector(`[id="${id}"]`);
    if (!button) return;
    button.onclick = UI.safely(async () => {
      button.disabled = true;
      try {
        await download();
      } finally {
        button.disabled = false;
      }
    });
  },

  // readText reads a chosen file as text. Excel saves "CSV UTF-8" as UTF-8, but a
  // plain "CSV" in the code page of Windows, which is Windows-1251 for Cyrillic; a
  // file that is not valid UTF-8 is read as Windows-1251.
  async readText(file) {
    if (file.size > Files.maxImportBytes) throw new Error(t("The file is too big: the limit is 1 MB."));
    const data = await file.arrayBuffer();
    try {
      return new TextDecoder("utf-8", { fatal: true }).decode(data);
    } catch (error) {
      return new TextDecoder("windows-1251").decode(data);
    }
  }
};
