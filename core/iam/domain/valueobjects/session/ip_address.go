package session

type IPAddress struct {
	value string
}

func NewIPAddress(value string) IPAddress { return IPAddress{value: value} }

func (address IPAddress) String() string { return address.value }

func (address IPAddress) Equal(other IPAddress) bool { return address.value == other.value }
