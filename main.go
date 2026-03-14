package main

import (
	"database/sql"
	"fmt"
	"math"
	"moshe-invoice/models"
	"net/url"
	"strconv"
	"time"

	"github.com/jung-kurt/gofpdf"
	_ "github.com/mattn/go-sqlite3"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

var db *sql.DB
var invoiceItems []models.InvoiceItem
var invoiceTable *widget.Table

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./invoices.db")
	if err != nil {
		panic(err)
	}
	initDB()
	link, _ := url.Parse("https://moshecrafts.com/")

	a := app.NewWithID("moshe.invoice")
	w := a.NewWindow("Invoice Generator - Moshe Crafts")
	w.Resize(fyne.NewSize(900, 600))

	// --- Business details ---
	bName := widget.NewEntry()
	bAddr := widget.NewEntry()
	bPhone := widget.NewEntry()
	bPostal := widget.NewEntry()
	bLogo := widget.NewLabel("No logo selected")

	selectLogoBtn := widget.NewButton("Upload Logo", func() {
		fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if r == nil {
				return
			}
			bLogo.SetText(r.URI().Path())
		}, w)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".jpg", ".png", ".jpeg"}))
		fd.Show()
	})

	saveBusinessBtn := widget.NewButton("Save Business Details", func() {
		_, err := db.Exec("DELETE FROM business")
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		_, err = db.Exec("INSERT INTO business(name,address,phone,postal,logo) VALUES(?,?,?,?,?)",
			bName.Text, bAddr.Text, bPhone.Text, bPostal.Text, bLogo.Text)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		dialog.ShowInformation("Saved", "Business details saved", w)
	})

	// add business details
	businessForm := container.NewVBox(
		widget.NewLabel("Business/Company Details"),
		widget.NewForm(
			widget.NewFormItem("Company Name", bName),
			widget.NewFormItem("Address", bAddr),
			widget.NewFormItem("Phone", bPhone),
			widget.NewFormItem("Postal", bPostal),
			widget.NewFormItem("Logo Path", bLogo),
		),
		selectLogoBtn,
		saveBusinessBtn,
	)

	// Load existing details if available
	loadBusinessDetails(bName, bAddr, bPhone, bPostal, bLogo)

	// --- Client details ---
	clientName := widget.NewEntry()
	clientName.SetPlaceHolder("Clinton Moshe")
	clientAddress := widget.NewEntry()
	clientAddress.SetPlaceHolder("P.O BOX 1004 VOI")
	clientPostal := widget.NewEntry()
	clientPostal.SetPlaceHolder("80304")
	clientPhone := widget.NewEntry()
	clientPhone.SetPlaceHolder("0700000222")

	clientForm := container.NewVBox(
		widget.NewLabel("Client Details"),
		widget.NewForm(
			widget.NewFormItem("Name", clientName),
			widget.NewFormItem("Address", clientAddress),
			widget.NewFormItem("Postal", clientPostal),
			widget.NewFormItem("Phone", clientPhone),
		),
	)

	// --- Due date ---
	dueDateEntry := widget.NewEntry()
	dueDateEntry.SetText(time.Now().Format("02-01-2006"))

	// add due date
	addDueBtn := widget.NewButton("Add", func() {
		if dueDateEntry.Text == "" {
			dueDateEntry.SetText(time.Now().Format("02-01-2006"))
		}
		dialog.ShowInformation("Due Date", "Added Due Date", w)
	})

	// edit due date
	editDueBtn := widget.NewButton("Edit", func() {
		dialog.ShowInformation("Edit Due Date", "Change due date in the entry box (DD-MM-YYYY).", w)
	})

	// delete due date
	deleteDueBtn := widget.NewButton("Delete", func() {
		dueDateEntry.SetText("")
	})

	// due date
	dueBox := container.NewVBox(
		widget.NewLabel("Invoice Due Date"),
		dueDateEntry,
		container.NewHBox(addDueBtn, editDueBtn, deleteDueBtn),
	)

	// Initialize table somewhere in main
	invoiceTable = buildInvoiceTable()
	itemsContainer := container.NewVScroll(invoiceTable)
	itemsContainer.SetMinSize(fyne.NewSize(600, 300))

	// Add invoice item
	addItemBtn := widget.NewButton("Add Item", func() {
		a := fyne.CurrentApp()
		w := a.Driver().AllWindows()[0]

		itemEntry := widget.NewEntry()
		itemEntry.SetPlaceHolder("Sugar 1kg")
		qtyEntry := widget.NewEntry()
		qtyEntry.SetPlaceHolder("2")
		priceEntry := widget.NewEntry()
		priceEntry.SetPlaceHolder("200")

		form := &widget.Form{
			Items: []*widget.FormItem{
				widget.NewFormItem("Item Name", itemEntry),
				widget.NewFormItem("Quantity", qtyEntry),
				widget.NewFormItem("Price", priceEntry),
			},
			OnSubmit: func() {
				if itemEntry.Text == "" || qtyEntry.Text == "" || priceEntry.Text == "" {
					dialog.ShowError(fmt.Errorf("all fields are required"), w)
					return
				}
				invoiceItems = append(invoiceItems, models.InvoiceItem{
					Item:  itemEntry.Text,
					Qty:   qtyEntry.Text,
					Price: priceEntry.Text,
				})
				invoiceTable.Refresh()
			},
		}

		dlg := dialog.NewCustom("Add Invoice Item", "Cancel", form, w)
		dlg.Resize(fyne.NewSize(400, 200))
		dlg.Show()
	})

	taxEntry := widget.NewEntry()
	taxEntry.SetPlaceHolder("Enter tax %")

	// generate invoice pdf
	generateBtn := widget.NewButton("Generate Invoice", func() {
		var bNameVal, bAddrVal, bPhoneVal, bPostalVal, bLogoVal string
		row := db.QueryRow("SELECT name,address,phone,postal,logo FROM business LIMIT 1")
		_ = row.Scan(&bNameVal, &bAddrVal, &bPhoneVal, &bPostalVal, &bLogoVal)

		// Get next invoice number
		var invoiceNumber int
		row2 := db.QueryRow("SELECT COALESCE(MAX(number),0)+1 FROM invoices")
		row2.Scan(&invoiceNumber)

		// --- PDF setup ---
		pdf := gofpdf.New("P", "mm", "A4", "")
		pdf.SetFont("Arial", "", 12)
		pdf.AliasNbPages("{nb}")

		// --- Global footer for all pages ---
		pdf.SetFooterFunc(func() {
			pdf.SetY(-15) // Position footer 15mm from bottom
			pdf.SetFont("Arial", "I", 9)
			footerText := "Powered by MosheCrafts | www.moshecrafts.com | +254 746 646 331"
			pdf.CellFormat(0, 10, footerText, "T", 0, "C", false, 0, "")
			pdf.CellFormat(0, 10, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "C", false, 0, "")
		})

		pdf.AddPage()

		// --- Logo ---
		if bLogoVal != "" {
			pdf.ImageOptions(bLogoVal, 10, 10, 30, 30, false,
				gofpdf.ImageOptions{ImageType: "", ReadDpi: true}, 0, "")
		}

		// --- Business details ---
		pdf.SetFont("Arial", "B", 12)
		pdf.SetXY(120, 10)
		pdf.MultiCell(80, 6, fmt.Sprintf("%s\n%s\n%s\n%s",
			bNameVal, bAddrVal, bPhoneVal, bPostalVal), "", "R", false)

		// --- Client details ---
		pdf.SetFont("Arial", "B", 11)
		startY := 50.0
		pdf.SetXY(10, startY)
		pdf.Cell(40, 8, "BILL TO:")
		pdf.Ln(6)
		pdf.SetFont("Arial", "", 11)
		clientText := fmt.Sprintf("Client: %s\nAddress: %s\nPostal: %s\nPhone: %s",
			clientName.Text, clientAddress.Text, clientPostal.Text, clientPhone.Text)
		pdf.MultiCell(100, 6, clientText, "", "", false)

		// --- Dynamic positioning ---
		clientEndY := pdf.GetY()
		pdf.SetFont("Arial", "B", 12)
		pdf.SetXY(130, startY)
		pdf.CellFormat(70, 6, fmt.Sprintf("INVOICE #: %d", invoiceNumber), "", 1, "R", false, 0, "")

		detailsStartY := pdf.GetY()
		if detailsStartY < clientEndY {
			detailsStartY = clientEndY
		}
		pdf.SetXY(130, detailsStartY)
		pdf.SetFont("Arial", "", 11)
		pdf.CellFormat(70, 6, "Generated On: "+time.Now().Format("02-01-2006 15:04:05"), "", 1, "R", false, 0, "")
		pdf.CellFormat(70, 6, "Due Date: "+dueDateEntry.Text, "", 1, "R", false, 0, "")

		// --- Table header ---
		tableStartY := pdf.GetY() + 10
		pdf.SetY(tableStartY)
		pdf.SetFont("Arial", "B", 11)
		pdf.SetFillColor(240, 240, 240)
		pdf.CellFormat(60, 8, "ITEM", "1", 0, "C", true, 0, "")
		pdf.CellFormat(40, 8, "QTY", "1", 0, "C", true, 0, "")
		pdf.CellFormat(30, 8, "PRICE", "1", 0, "C", true, 0, "")
		pdf.CellFormat(60, 8, "TOTAL", "1", 1, "C", true, 0, "")

		// --- Table body ---
		pdf.SetFont("Arial", "", 11)
		subtotal := 0.0
		taxPercent, _ := strconv.ParseFloat(taxEntry.Text, 64)

		for _, it := range invoiceItems {
			qty, _ := strconv.ParseFloat(it.Qty, 64)
			price, _ := strconv.ParseFloat(it.Price, 64)
			lineTotal := roundFloat(qty*price, 2)
			subtotal += lineTotal

			pdf.CellFormat(60, 8, it.Item, "1", 0, "", false, 0, "")
			pdf.CellFormat(40, 8, fmt.Sprintf("%.2f", qty), "1", 0, "C", false, 0, "")
			pdf.CellFormat(30, 8, fmt.Sprintf("%.2f", price), "1", 0, "R", false, 0, "")
			pdf.CellFormat(60, 8, fmt.Sprintf("%.2f", lineTotal), "1", 1, "R", false, 0, "")
		}

		// --- Totals ---
		taxAmount := subtotal * taxPercent / 100
		total := subtotal + taxAmount

		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(120, 8, "")
		pdf.Cell(40, 8, "SUBTOTAL:")
		pdf.Cell(40, 8, fmt.Sprintf("Ksh. %.2f", subtotal))
		pdf.Ln(8)
		pdf.Cell(120, 8, "")
		pdf.Cell(40, 8, fmt.Sprintf("TAX (%.2f%%):", taxPercent))
		pdf.Cell(40, 8, fmt.Sprintf("Ksh. %.2f", taxAmount))
		pdf.Ln(8)
		pdf.Cell(120, 8, "")
		pdf.Cell(40, 8, "TOTAL:")
		pdf.Cell(40, 8, fmt.Sprintf("Ksh. %.2f", total))

		// --- Save PDF ---
		filename := fmt.Sprintf("%s_invoice_%d.pdf", clientName.Text, invoiceNumber)
		err := pdf.OutputFileAndClose(filename)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}

		// --- Save invoice in DB ---
		_, _ = db.Exec(`INSERT INTO invoices(number,client_name,client_address,client_postal,client_phone,date,due_date,total)
	VALUES(?,?,?,?,?,?,?,?)`,
			invoiceNumber, clientName.Text, clientAddress.Text, clientPostal.Text, clientPhone.Text,
			time.Now().Format("02-01-2006"), dueDateEntry.Text, total)

		dialog.ShowInformation("Success", "Invoice generated: "+filename, w)
	})

	// income tab
	invoiceTab := container.NewVScroll(container.NewVBox(
		container.NewGridWithColumns(2, clientForm, container.NewVBox(dueBox, container.NewVBox(
			widget.NewLabel("Tax (%)"),
			taxEntry,
		))),
		widget.NewLabel("Invoice Items"),
		container.NewGridWithColumns(2, addItemBtn, generateBtn),
		container.NewStack(itemsContainer),
	))

	// --- Contact/Enquiry tab ---
	contactTab := container.NewVScroll(container.NewVBox(
		widget.NewLabelWithStyle("Contact & Enquiries", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("For enquiries regarding this invoice generator or other custom applications, please reach out using the details below:"),
		widget.NewLabel(""),
		widget.NewLabelWithStyle("Name:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Clinton Moshe"),
		widget.NewLabelWithStyle("Email:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("clintonmwachia9@gmail.com"),
		widget.NewLabelWithStyle("Phone:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("+254 746 646 331"),
		widget.NewLabelWithStyle("Website:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewHyperlink("Moshe Crafts", link),
		widget.NewLabelWithStyle("Address:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Voi, Kenya"),
		widget.NewLabel(""),
		widget.NewLabel("We develop custom desktop applications and critical backend servers."),
	))

	// all tabs
	tabs := container.NewAppTabs(
		container.NewTabItem("Details", businessForm),
		container.NewTabItem("Invoice", invoiceTab),
		container.NewTabItem("Contact", contactTab),
	)

	w.SetContent(tabs)
	w.ShowAndRun()
}

func roundFloat(val float64, precision uint) float64 {
	ratio := math.Pow(10, float64(precision))
	return math.Round(val*ratio) / ratio
}

func buildInvoiceTable() *widget.Table {
	table := widget.NewTable(
		func() (int, int) {
			if len(invoiceItems) == 0 {
				return 2, 5 // header + total row, 5 columns: Item, Qty, Price, Amount, Actions
			}
			return len(invoiceItems) + 2, 5 // +1 header, +1 total row
		},
		func() fyne.CanvasObject {
			// Columns 0-3: labels, Column 4: buttons
			label := widget.NewLabel("template")
			editBtn := widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), nil)
			delBtn := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			actions := container.NewHBox(editBtn, delBtn)
			return container.NewStack(label, actions)
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			cell := obj.(*fyne.Container)

			if id.Row == 0 {
				// Header
				headers := []string{"ITEM", "QTY", "PRICE", "TOTAL", "ACTIONS"}
				label := cell.Objects[0].(*widget.Label)
				label.SetText(headers[id.Col])
				label.Show()
				if len(cell.Objects) > 1 {
					cell.Objects[1].Hide()
				}
			} else if id.Row == len(invoiceItems)+1 {
				// Total row
				label := cell.Objects[0].(*widget.Label)
				switch id.Col {
				case 0:
					label.SetText("TOTAL")
					label.Show()
				case 3:
					// Sum amounts
					total := 0.0
					for _, it := range invoiceItems {
						qty, _ := strconv.ParseFloat(it.Qty, 64)
						price, _ := strconv.ParseFloat(it.Price, 64)
						total += roundFloat(qty*price, 2)
					}
					label.SetText(fmt.Sprintf("%.2f", total))
					label.Show()
				default:
					label.SetText("")
					label.Show()
				}
				if len(cell.Objects) > 1 {
					cell.Objects[1].Hide()
				}
			} else {
				// Normal data rows
				dataRow := invoiceItems[id.Row-1]
				if id.Col < 4 {
					label := cell.Objects[0].(*widget.Label)
					switch id.Col {
					case 0:
						label.SetText(dataRow.Item)
					case 1:
						label.SetText(dataRow.Qty)
					case 2:
						label.SetText(dataRow.Price)
					case 3:
						qty, _ := strconv.ParseFloat(dataRow.Qty, 64)
						price, _ := strconv.ParseFloat(dataRow.Price, 64)
						label.SetText(fmt.Sprintf("%.2f", roundFloat(qty*price, 2)))
					}
					label.Show()
					if len(cell.Objects) > 1 {
						cell.Objects[1].Hide()
					}
				} else {
					// Actions column
					if len(cell.Objects) > 1 {
						actions := cell.Objects[1].(*fyne.Container)
						editBtn := actions.Objects[0].(*widget.Button)
						delBtn := actions.Objects[1].(*widget.Button)

						editBtn.OnTapped = func() { openDialog(id.Row - 1) }
						delBtn.OnTapped = func() {
							invoiceItems = append(invoiceItems[:id.Row-1], invoiceItems[id.Row:]...)
							invoiceTable.Refresh()
						}
						actions.Show()
					}
					cell.Objects[0].Hide()
				}
			}
		},
	)
	table.SetColumnWidth(0, 200)
	table.SetColumnWidth(1, 100)
	table.SetColumnWidth(2, 100)
	table.SetColumnWidth(3, 200)
	return table
}

func openDialog(index int) {
	a := fyne.CurrentApp()
	w := a.Driver().AllWindows()[0]

	it := invoiceItems[index]

	itemEntry := widget.NewEntry()
	itemEntry.SetText(it.Item)
	qtyEntry := widget.NewEntry()
	qtyEntry.SetText(it.Qty)
	priceEntry := widget.NewEntry()
	priceEntry.SetText(it.Price)

	form := &widget.Form{
		Items: []*widget.FormItem{
			widget.NewFormItem("Item Name", itemEntry),
			widget.NewFormItem("Quantity", qtyEntry),
			widget.NewFormItem("Price", priceEntry),
		},
		OnSubmit: func() {
			if itemEntry.Text == "" || qtyEntry.Text == "" || priceEntry.Text == "" {
				dialog.ShowError(fmt.Errorf("all fields are required"), w)
				return
			}
			// Update
			invoiceItems[index] = models.InvoiceItem{
				Item:  itemEntry.Text,
				Qty:   qtyEntry.Text,
				Price: priceEntry.Text,
			}
			invoiceTable.Refresh()
		},
	}

	dlg := dialog.NewCustom("Edit Invoice Item", "Cancel", form, w)
	dlg.Resize(fyne.NewSize(400, 200))
	dlg.Show()
}

func loadBusinessDetails(bName, bAddr, bPhone, bPostal *widget.Entry, bLogo *widget.Label) {
	row := db.QueryRow("SELECT name,address,phone,postal,logo FROM business LIMIT 1")
	var name, addr, phone, postal, logo string
	err := row.Scan(&name, &addr, &phone, &postal, &logo)
	if err != nil {
		if err != sql.ErrNoRows {
			fmt.Println("Error loading business details:", err)
		}
		return
	}

	// Set entries
	bName.SetText(name)
	bAddr.SetText(addr)
	bPhone.SetText(phone)
	bPostal.SetText(postal)
	bLogo.SetText(logo)
}

// initialise db
func initDB() {
	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS business(
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        name TEXT,
        address TEXT,
        phone TEXT,
        postal TEXT,
        logo TEXT
    );`)

	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS invoices(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		number INTEGER,
		client_name TEXT,
		client_address TEXT,
		client_postal TEXT,
		client_phone TEXT,
		date TEXT,
		due_date TEXT,
		total REAL
	);`)
}
