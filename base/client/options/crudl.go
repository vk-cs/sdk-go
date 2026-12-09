package options

type CreateOptions struct {
	*Options
	IdempotencyKey *string
}

func (o *CreateOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

func (o *CreateOptions) GetIdempotencyKey() *string {
	if o != nil && o.IdempotencyKey != nil {
		return o.IdempotencyKey
	}

	return nil
}

type ReadOptions struct {
	*Options
}

func (o *ReadOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

type UpdateOptions struct {
	*Options
	IdempotencyKey *string
}

func (o *UpdateOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

func (o *UpdateOptions) GetIdempotencyKey() *string {
	if o != nil && o.IdempotencyKey != nil {
		return o.IdempotencyKey
	}

	return nil
}

type DeleteOptions struct {
	*Options
	IdempotencyKey *string
}

func (o *DeleteOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}

func (o *DeleteOptions) GetIdempotencyKey() *string {
	if o != nil && o.IdempotencyKey != nil {
		return o.IdempotencyKey
	}

	return nil
}

type ListOptions struct {
	*Options
}

func (o *ListOptions) GetOptions() *Options {
	if o != nil && o.Options != nil {
		return o.Options
	}

	return nil
}
