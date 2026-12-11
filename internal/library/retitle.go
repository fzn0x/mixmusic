package library

// Retitle names an item of a service as title wherever the library keeps
// a mark of it: its pin, its hiding, its place in a folder and its tags.
// The sidebar and the pages that show a mark where the item itself isn't
// at hand then follow a rename made on the service (#920). An empty title
// changes nothing.
func (l *Library) Retitle(id, title string) error {
	if title == "" {
		return nil
	}
	retitle := func(marks []Mark) {
		for i := range marks {
			if marks[i].ID == id {
				marks[i].Title = title
			}
		}
	}
	err := l.file.Update(func(d *Data) error {
		retitle(d.Pins)
		retitle(d.Hidden)
		for i := range d.Folders {
			retitle(d.Folders[i].Items)
		}
		for i := range d.Tags {
			retitle(d.Tags[i].Items)
		}
		return nil
	})
	l.indexMarks()
	return err
}

