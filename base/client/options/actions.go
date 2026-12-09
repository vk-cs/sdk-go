package options

type ActionOptions struct {
	*Options
	IdempotencyKey *string
}

func (o *ActionOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

func (o *ActionOptions) GetIdempotencyKey() *string {
	if o != nil && o.IdempotencyKey != nil {
		return o.IdempotencyKey
	}

	return nil
}

type ReadActionOptions struct {
	*Options
}

func (o *ReadActionOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}
