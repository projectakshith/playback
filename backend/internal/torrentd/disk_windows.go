package torrentd

import "golang.org/x/sys/windows"

func diskFreeBytes(path string) (int64, error) {
	directory, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(directory, &free, nil, nil); err != nil {
		return 0, err
	}
	return int64(free), nil
}
