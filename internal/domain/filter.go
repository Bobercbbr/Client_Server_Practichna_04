package domain

// DeviceFilter задає критерії вибірки пристроїв із колекції.
// Порожнє поле означає, що за цим критерієм фільтрація не виконується.
type DeviceFilter struct {
	Status string
	Type   string
}

// Matches перевіряє, чи відповідає пристрій усім заданим критеріям.
func (f DeviceFilter) Matches(d Device) bool {
	if f.Status != "" && d.Status != f.Status {
		return false
	}
	if f.Type != "" && d.Type != f.Type {
		return false
	}
	return true
}
