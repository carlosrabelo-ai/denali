package spool

import "unsafe"

type systemTime struct {
	Year         uint16
	Month        uint16
	DayOfWeek    uint16
	Day          uint16
	Hour         uint16
	Minute       uint16
	Second       uint16
	Milliseconds uint16
}

type jobInfo2 struct {
	JobID              uint32
	PrinterName        *uint16
	MachineName        *uint16
	UserName           *uint16
	Document           *uint16
	NotifyName         *uint16
	Datatype           *uint16
	PrintProcessor     *uint16
	Parameters         *uint16
	DriverName         *uint16
	DevMode            uintptr
	StatusText         *uint16
	SecurityDescriptor uintptr
	Status             uint32
	Priority           uint32
	Position           uint32
	StartTime          uint32
	UntilTime          uint32
	TotalPages         uint32
	Size               uint32
	Submitted          systemTime
	Time               uint32
	PagesPrinted       uint32
}

func layoutOK() bool {
	var info jobInfo2
	size := unsafe.Sizeof(info)
	printerOff := unsafe.Offsetof(info.PrinterName)
	statusOff := unsafe.Offsetof(info.Status)
	submittedOff := unsafe.Offsetof(info.Submitted)
	pagesPrintedOff := unsafe.Offsetof(info.PagesPrinted)

	if unsafe.Sizeof(uintptr(0)) == 8 {
		return size == 160 &&
			printerOff == 8 &&
			statusOff == 104 &&
			submittedOff == 132 &&
			pagesPrintedOff == 152
	}
	return size == 104 &&
		printerOff == 4 &&
		statusOff == 52 &&
		submittedOff == 80 &&
		pagesPrintedOff == 100
}
