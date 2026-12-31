package jrt

type (
	Exception                              = Throwable
	Error                                  = Throwable
	RuntimeException                       = Throwable
	AssertionError                         = Throwable
	LinkageError                           = Throwable
	ExceptionInInitializerError            = Throwable
	VirtualMachineError                    = Throwable
	OutOfMemoryError                       = Throwable
	StackOverflowError                     = Throwable
	IllegalArgumentException               = Throwable
	IllegalStateException                  = Throwable
	NumberFormatException                  = Throwable
	NullPointerException                   = Throwable
	ClassCastException                     = Throwable
	ArithmeticException                    = Throwable
	NegativeArraySizeException             = Throwable
	ArrayStoreException                    = Throwable
	UnsupportedOperationException          = Throwable
	IndexOutOfBoundsException              = Throwable
	ArrayIndexOutOfBoundsException         = Throwable
	StringIndexOutOfBoundsException        = Throwable
	SecurityException                      = Throwable
	CloneNotSupportedException             = Throwable
	InterruptedException                   = Throwable
	ReflectiveOperationException           = Throwable
	NoSuchFieldException                   = Throwable
	NoSuchMethodException                  = Throwable
	IllegalAccessException                 = Throwable
	ClassNotFoundException                 = Throwable
	NoSuchElementException                 = Throwable
	InputMismatchException                 = Throwable
	ConcurrentModificationException        = Throwable
	EmptyStackException                    = Throwable
	IllegalFormatException                 = Throwable
	UnknownFormatConversionException       = Throwable
	IllegalFormatConversionException       = Throwable
	MissingFormatArgumentException         = Throwable
	MissingFormatWidthException            = Throwable
	DuplicateFormatFlagsException          = Throwable
	FormatFlagsConversionMismatchException = Throwable
	IllegalFormatFlagsException            = Throwable
	IllegalFormatPrecisionException        = Throwable
	IllegalFormatWidthException            = Throwable
	PatternSyntaxException                 = Throwable
	IOException                            = Throwable
	UncheckedIOException                   = Throwable
	FileNotFoundException                  = Throwable
	EOFException                           = Throwable
	UnsupportedEncodingException           = Throwable
	CharacterCodingException               = Throwable
	MalformedInputException                = Throwable
	IllegalCharsetNameException            = Throwable
	UnsupportedCharsetException            = Throwable
	FileSystemException                    = Throwable
	NoSuchFileException                    = Throwable
	FileAlreadyExistsException             = Throwable
	DirectoryNotEmptyException             = Throwable
	NotDirectoryException                  = Throwable
	AccessDeniedException                  = Throwable
	InvalidPathException                   = Throwable
	ZipException                           = Throwable
	SQLException                           = Throwable
	BatchUpdateException                   = Throwable
	SQLiteException                        = Throwable
	BufferUnderflowException               = Throwable
	BufferOverflowException                = Throwable
	GeneralSecurityException               = Throwable
	NoSuchAlgorithmException               = Throwable
	ExecutionException                     = Throwable
	TimeoutException                       = Throwable
	ComparisonFailure                      = Throwable
	AssumptionViolatedException            = Throwable
	ArrayComparisonFailure                 = Throwable
)

var (
	Throwable_class                              = &ThrowableClass{"java.lang.Throwable", nil}
	Exception_class                              = &ThrowableClass{"java.lang.Exception", Throwable_class}
	Error_class                                  = &ThrowableClass{"java.lang.Error", Throwable_class}
	RuntimeException_class                       = &ThrowableClass{"java.lang.RuntimeException", Exception_class}
	AssertionError_class                         = &ThrowableClass{"java.lang.AssertionError", Error_class}
	LinkageError_class                           = &ThrowableClass{"java.lang.LinkageError", Error_class}
	ExceptionInInitializerError_class            = &ThrowableClass{"java.lang.ExceptionInInitializerError", LinkageError_class}
	VirtualMachineError_class                    = &ThrowableClass{"java.lang.VirtualMachineError", Error_class}
	OutOfMemoryError_class                       = &ThrowableClass{"java.lang.OutOfMemoryError", VirtualMachineError_class}
	StackOverflowError_class                     = &ThrowableClass{"java.lang.StackOverflowError", VirtualMachineError_class}
	IllegalArgumentException_class               = &ThrowableClass{"java.lang.IllegalArgumentException", RuntimeException_class}
	IllegalStateException_class                  = &ThrowableClass{"java.lang.IllegalStateException", RuntimeException_class}
	NumberFormatException_class                  = &ThrowableClass{"java.lang.NumberFormatException", IllegalArgumentException_class}
	NullPointerException_class                   = &ThrowableClass{"java.lang.NullPointerException", RuntimeException_class}
	ClassCastException_class                     = &ThrowableClass{"java.lang.ClassCastException", RuntimeException_class}
	ArithmeticException_class                    = &ThrowableClass{"java.lang.ArithmeticException", RuntimeException_class}
	NegativeArraySizeException_class             = &ThrowableClass{"java.lang.NegativeArraySizeException", RuntimeException_class}
	ArrayStoreException_class                    = &ThrowableClass{"java.lang.ArrayStoreException", RuntimeException_class}
	UnsupportedOperationException_class          = &ThrowableClass{"java.lang.UnsupportedOperationException", RuntimeException_class}
	IndexOutOfBoundsException_class              = &ThrowableClass{"java.lang.IndexOutOfBoundsException", RuntimeException_class}
	ArrayIndexOutOfBoundsException_class         = &ThrowableClass{"java.lang.ArrayIndexOutOfBoundsException", IndexOutOfBoundsException_class}
	StringIndexOutOfBoundsException_class        = &ThrowableClass{"java.lang.StringIndexOutOfBoundsException", IndexOutOfBoundsException_class}
	SecurityException_class                      = &ThrowableClass{"java.lang.SecurityException", RuntimeException_class}
	CloneNotSupportedException_class             = &ThrowableClass{"java.lang.CloneNotSupportedException", Exception_class}
	InterruptedException_class                   = &ThrowableClass{"java.lang.InterruptedException", Exception_class}
	ReflectiveOperationException_class           = &ThrowableClass{"java.lang.ReflectiveOperationException", Exception_class}
	NoSuchFieldException_class                   = &ThrowableClass{"java.lang.NoSuchFieldException", ReflectiveOperationException_class}
	NoSuchMethodException_class                  = &ThrowableClass{"java.lang.NoSuchMethodException", ReflectiveOperationException_class}
	IllegalAccessException_class                 = &ThrowableClass{"java.lang.IllegalAccessException", ReflectiveOperationException_class}
	ClassNotFoundException_class                 = &ThrowableClass{"java.lang.ClassNotFoundException", ReflectiveOperationException_class}
	NoSuchElementException_class                 = &ThrowableClass{"java.util.NoSuchElementException", RuntimeException_class}
	InputMismatchException_class                 = &ThrowableClass{"java.util.InputMismatchException", NoSuchElementException_class}
	ConcurrentModificationException_class        = &ThrowableClass{"java.util.ConcurrentModificationException", RuntimeException_class}
	EmptyStackException_class                    = &ThrowableClass{"java.util.EmptyStackException", RuntimeException_class}
	IllegalFormatException_class                 = &ThrowableClass{"java.util.IllegalFormatException", IllegalArgumentException_class}
	UnknownFormatConversionException_class       = &ThrowableClass{"java.util.UnknownFormatConversionException", IllegalFormatException_class}
	IllegalFormatConversionException_class       = &ThrowableClass{"java.util.IllegalFormatConversionException", IllegalFormatException_class}
	MissingFormatArgumentException_class         = &ThrowableClass{"java.util.MissingFormatArgumentException", IllegalFormatException_class}
	MissingFormatWidthException_class            = &ThrowableClass{"java.util.MissingFormatWidthException", IllegalFormatException_class}
	DuplicateFormatFlagsException_class          = &ThrowableClass{"java.util.DuplicateFormatFlagsException", IllegalFormatException_class}
	FormatFlagsConversionMismatchException_class = &ThrowableClass{"java.util.FormatFlagsConversionMismatchException", IllegalFormatException_class}
	IllegalFormatFlagsException_class            = &ThrowableClass{"java.util.IllegalFormatFlagsException", IllegalFormatException_class}
	IllegalFormatPrecisionException_class        = &ThrowableClass{"java.util.IllegalFormatPrecisionException", IllegalFormatException_class}
	IllegalFormatWidthException_class            = &ThrowableClass{"java.util.IllegalFormatWidthException", IllegalFormatException_class}
	PatternSyntaxException_class                 = &ThrowableClass{"java.util.regex.PatternSyntaxException", IllegalArgumentException_class}
	IOException_class                            = &ThrowableClass{"java.io.IOException", Exception_class}
	UncheckedIOException_class                   = &ThrowableClass{"java.io.UncheckedIOException", RuntimeException_class}
	FileNotFoundException_class                  = &ThrowableClass{"java.io.FileNotFoundException", IOException_class}
	EOFException_class                           = &ThrowableClass{"java.io.EOFException", IOException_class}
	UnsupportedEncodingException_class           = &ThrowableClass{"java.io.UnsupportedEncodingException", IOException_class}
	CharacterCodingException_class               = &ThrowableClass{"java.nio.charset.CharacterCodingException", IOException_class}
	MalformedInputException_class                = &ThrowableClass{"java.nio.charset.MalformedInputException", CharacterCodingException_class}
	IllegalCharsetNameException_class            = &ThrowableClass{"java.nio.charset.IllegalCharsetNameException", IllegalArgumentException_class}
	UnsupportedCharsetException_class            = &ThrowableClass{"java.nio.charset.UnsupportedCharsetException", IllegalArgumentException_class}
	FileSystemException_class                    = &ThrowableClass{"java.nio.file.FileSystemException", IOException_class}
	NoSuchFileException_class                    = &ThrowableClass{"java.nio.file.NoSuchFileException", FileSystemException_class}
	FileAlreadyExistsException_class             = &ThrowableClass{"java.nio.file.FileAlreadyExistsException", FileSystemException_class}
	DirectoryNotEmptyException_class             = &ThrowableClass{"java.nio.file.DirectoryNotEmptyException", FileSystemException_class}
	NotDirectoryException_class                  = &ThrowableClass{"java.nio.file.NotDirectoryException", FileSystemException_class}
	AccessDeniedException_class                  = &ThrowableClass{"java.nio.file.AccessDeniedException", FileSystemException_class}
	InvalidPathException_class                   = &ThrowableClass{"java.nio.file.InvalidPathException", IllegalArgumentException_class}
	ZipException_class                           = &ThrowableClass{"java.util.zip.ZipException", IOException_class}
	SQLException_class                           = &ThrowableClass{"java.sql.SQLException", Exception_class}
	BatchUpdateException_class                   = &ThrowableClass{"java.sql.BatchUpdateException", SQLException_class}
	SQLiteException_class                        = &ThrowableClass{"org.sqlite.SQLiteException", SQLException_class}
	BufferUnderflowException_class               = &ThrowableClass{"java.nio.BufferUnderflowException", RuntimeException_class}
	BufferOverflowException_class                = &ThrowableClass{"java.nio.BufferOverflowException", RuntimeException_class}
	GeneralSecurityException_class               = &ThrowableClass{"java.security.GeneralSecurityException", Exception_class}
	NoSuchAlgorithmException_class               = &ThrowableClass{"java.security.NoSuchAlgorithmException", GeneralSecurityException_class}
	ExecutionException_class                     = &ThrowableClass{"java.util.concurrent.ExecutionException", Exception_class}
	TimeoutException_class                       = &ThrowableClass{"java.util.concurrent.TimeoutException", Exception_class}
	ComparisonFailure_class                      = &ThrowableClass{"org.junit.ComparisonFailure", AssertionError_class}
	AssumptionViolatedException_class            = &ThrowableClass{"org.junit.AssumptionViolatedException", RuntimeException_class}
	ArrayComparisonFailure_class                 = &ThrowableClass{"org.junit.internal.ArrayComparisonFailure", AssertionError_class}
)

func NewThrowable() *Throwable { return newThrowable(Throwable_class, NullString, nil) }
func NewThrowable_String(message string) *Throwable {
	return newThrowable(Throwable_class, message, nil)
}
func NewThrowable_String_Throwable(message string, cause Throwing) *Throwable {
	return newThrowable(Throwable_class, message, asCause(cause))
}
func NewThrowable_Throwable(cause Throwing) *Throwable {
	c := asCause(cause)
	return newThrowable(Throwable_class, causeText(c), c)
}
func NewException() *Exception { return newThrowable(Exception_class, NullString, nil) }
func NewException_String(message string) *Exception {
	return newThrowable(Exception_class, message, nil)
}
func NewException_String_Throwable(message string, cause Throwing) *Exception {
	return newThrowable(Exception_class, message, asCause(cause))
}
func NewException_Throwable(cause Throwing) *Exception {
	c := asCause(cause)
	return newThrowable(Exception_class, causeText(c), c)
}
func NewError() *Error                      { return newThrowable(Error_class, NullString, nil) }
func NewError_String(message string) *Error { return newThrowable(Error_class, message, nil) }
func NewError_String_Throwable(message string, cause Throwing) *Error {
	return newThrowable(Error_class, message, asCause(cause))
}
func NewError_Throwable(cause Throwing) *Error {
	c := asCause(cause)
	return newThrowable(Error_class, causeText(c), c)
}
func NewRuntimeException(message string) *RuntimeException {
	return newThrowable(RuntimeException_class, message, nil)
}
func NewRuntimeException_String(message string) *RuntimeException {
	return newThrowable(RuntimeException_class, message, nil)
}
func NewRuntimeException_String_Throwable(message string, cause Throwing) *RuntimeException {
	return newThrowable(RuntimeException_class, message, asCause(cause))
}
func NewRuntimeException_Throwable(cause Throwing) *RuntimeException {
	c := asCause(cause)
	return newThrowable(RuntimeException_class, causeText(c), c)
}
func NewAssertionError(detail any) *AssertionError {
	t, _ := Obj(detail).(*Throwable)
	return newThrowable(AssertionError_class, ToString(detail), t)
}
func NewAssertionError_String(message string) *AssertionError {
	return newThrowable(AssertionError_class, message, nil)
}
func NewAssertionError_String_Throwable(message string, cause Throwing) *AssertionError {
	return newThrowable(AssertionError_class, message, asCause(cause))
}
func NewAssertionError_Throwable(cause Throwing) *AssertionError {
	c := asCause(cause)
	return newThrowable(AssertionError_class, causeText(c), c)
}
func NewLinkageError() *LinkageError { return newThrowable(LinkageError_class, NullString, nil) }
func NewLinkageError_String(message string) *LinkageError {
	return newThrowable(LinkageError_class, message, nil)
}
func NewLinkageError_String_Throwable(message string, cause Throwing) *LinkageError {
	return newThrowable(LinkageError_class, message, asCause(cause))
}
func NewLinkageError_Throwable(cause Throwing) *LinkageError {
	c := asCause(cause)
	return newThrowable(LinkageError_class, causeText(c), c)
}
func NewExceptionInInitializerError() *ExceptionInInitializerError {
	return newThrowable(ExceptionInInitializerError_class, NullString, nil)
}
func NewExceptionInInitializerError_String(message string) *ExceptionInInitializerError {
	return newThrowable(ExceptionInInitializerError_class, message, nil)
}
func NewExceptionInInitializerError_String_Throwable(message string, cause Throwing) *ExceptionInInitializerError {
	return newThrowable(ExceptionInInitializerError_class, message, asCause(cause))
}
func NewExceptionInInitializerError_Throwable(cause Throwing) *ExceptionInInitializerError {
	c := asCause(cause)
	return newThrowable(ExceptionInInitializerError_class, causeText(c), c)
}
func NewVirtualMachineError() *VirtualMachineError {
	return newThrowable(VirtualMachineError_class, NullString, nil)
}
func NewVirtualMachineError_String(message string) *VirtualMachineError {
	return newThrowable(VirtualMachineError_class, message, nil)
}
func NewVirtualMachineError_String_Throwable(message string, cause Throwing) *VirtualMachineError {
	return newThrowable(VirtualMachineError_class, message, asCause(cause))
}
func NewVirtualMachineError_Throwable(cause Throwing) *VirtualMachineError {
	c := asCause(cause)
	return newThrowable(VirtualMachineError_class, causeText(c), c)
}
func NewOutOfMemoryError() *OutOfMemoryError {
	return newThrowable(OutOfMemoryError_class, NullString, nil)
}
func NewOutOfMemoryError_String(message string) *OutOfMemoryError {
	return newThrowable(OutOfMemoryError_class, message, nil)
}
func NewOutOfMemoryError_String_Throwable(message string, cause Throwing) *OutOfMemoryError {
	return newThrowable(OutOfMemoryError_class, message, asCause(cause))
}
func NewOutOfMemoryError_Throwable(cause Throwing) *OutOfMemoryError {
	c := asCause(cause)
	return newThrowable(OutOfMemoryError_class, causeText(c), c)
}
func NewStackOverflowError() *StackOverflowError {
	return newThrowable(StackOverflowError_class, NullString, nil)
}
func NewStackOverflowError_String(message string) *StackOverflowError {
	return newThrowable(StackOverflowError_class, message, nil)
}
func NewStackOverflowError_String_Throwable(message string, cause Throwing) *StackOverflowError {
	return newThrowable(StackOverflowError_class, message, asCause(cause))
}
func NewStackOverflowError_Throwable(cause Throwing) *StackOverflowError {
	c := asCause(cause)
	return newThrowable(StackOverflowError_class, causeText(c), c)
}
func NewIllegalArgumentException(message string) *IllegalArgumentException {
	return newThrowable(IllegalArgumentException_class, message, nil)
}
func NewIllegalArgumentException_String(message string) *IllegalArgumentException {
	return newThrowable(IllegalArgumentException_class, message, nil)
}
func NewIllegalArgumentException_String_Throwable(message string, cause Throwing) *IllegalArgumentException {
	return newThrowable(IllegalArgumentException_class, message, asCause(cause))
}
func NewIllegalArgumentException_Throwable(cause Throwing) *IllegalArgumentException {
	c := asCause(cause)
	return newThrowable(IllegalArgumentException_class, causeText(c), c)
}
func NewIllegalStateException() *IllegalStateException {
	return newThrowable(IllegalStateException_class, NullString, nil)
}
func NewIllegalStateException_String(message string) *IllegalStateException {
	return newThrowable(IllegalStateException_class, message, nil)
}
func NewIllegalStateException_String_Throwable(message string, cause Throwing) *IllegalStateException {
	return newThrowable(IllegalStateException_class, message, asCause(cause))
}
func NewIllegalStateException_Throwable(cause Throwing) *IllegalStateException {
	c := asCause(cause)
	return newThrowable(IllegalStateException_class, causeText(c), c)
}
func NewNumberFormatException() *NumberFormatException {
	return newThrowable(NumberFormatException_class, NullString, nil)
}
func NewNumberFormatException_String(message string) *NumberFormatException {
	return newThrowable(NumberFormatException_class, message, nil)
}
func NewNumberFormatException_String_Throwable(message string, cause Throwing) *NumberFormatException {
	return newThrowable(NumberFormatException_class, message, asCause(cause))
}
func NewNumberFormatException_Throwable(cause Throwing) *NumberFormatException {
	c := asCause(cause)
	return newThrowable(NumberFormatException_class, causeText(c), c)
}
func NewNullPointerException() *NullPointerException {
	return newThrowable(NullPointerException_class, NullString, nil)
}
func NewNullPointerException_String(message string) *NullPointerException {
	return newThrowable(NullPointerException_class, message, nil)
}
func NewNullPointerException_String_Throwable(message string, cause Throwing) *NullPointerException {
	return newThrowable(NullPointerException_class, message, asCause(cause))
}
func NewNullPointerException_Throwable(cause Throwing) *NullPointerException {
	c := asCause(cause)
	return newThrowable(NullPointerException_class, causeText(c), c)
}
func NewClassCastException() *ClassCastException {
	return newThrowable(ClassCastException_class, NullString, nil)
}
func NewClassCastException_String(message string) *ClassCastException {
	return newThrowable(ClassCastException_class, message, nil)
}
func NewClassCastException_String_Throwable(message string, cause Throwing) *ClassCastException {
	return newThrowable(ClassCastException_class, message, asCause(cause))
}
func NewClassCastException_Throwable(cause Throwing) *ClassCastException {
	c := asCause(cause)
	return newThrowable(ClassCastException_class, causeText(c), c)
}
func NewArithmeticException() *ArithmeticException {
	return newThrowable(ArithmeticException_class, NullString, nil)
}
func NewArithmeticException_String(message string) *ArithmeticException {
	return newThrowable(ArithmeticException_class, message, nil)
}
func NewArithmeticException_String_Throwable(message string, cause Throwing) *ArithmeticException {
	return newThrowable(ArithmeticException_class, message, asCause(cause))
}
func NewArithmeticException_Throwable(cause Throwing) *ArithmeticException {
	c := asCause(cause)
	return newThrowable(ArithmeticException_class, causeText(c), c)
}
func NewNegativeArraySizeException() *NegativeArraySizeException {
	return newThrowable(NegativeArraySizeException_class, NullString, nil)
}
func NewNegativeArraySizeException_String(message string) *NegativeArraySizeException {
	return newThrowable(NegativeArraySizeException_class, message, nil)
}
func NewNegativeArraySizeException_String_Throwable(message string, cause Throwing) *NegativeArraySizeException {
	return newThrowable(NegativeArraySizeException_class, message, asCause(cause))
}
func NewNegativeArraySizeException_Throwable(cause Throwing) *NegativeArraySizeException {
	c := asCause(cause)
	return newThrowable(NegativeArraySizeException_class, causeText(c), c)
}
func NewArrayStoreException() *ArrayStoreException {
	return newThrowable(ArrayStoreException_class, NullString, nil)
}
func NewArrayStoreException_String(message string) *ArrayStoreException {
	return newThrowable(ArrayStoreException_class, message, nil)
}
func NewArrayStoreException_String_Throwable(message string, cause Throwing) *ArrayStoreException {
	return newThrowable(ArrayStoreException_class, message, asCause(cause))
}
func NewArrayStoreException_Throwable(cause Throwing) *ArrayStoreException {
	c := asCause(cause)
	return newThrowable(ArrayStoreException_class, causeText(c), c)
}
func NewUnsupportedOperationException() *UnsupportedOperationException {
	return newThrowable(UnsupportedOperationException_class, NullString, nil)
}
func NewUnsupportedOperationException_String(message string) *UnsupportedOperationException {
	return newThrowable(UnsupportedOperationException_class, message, nil)
}
func NewUnsupportedOperationException_String_Throwable(message string, cause Throwing) *UnsupportedOperationException {
	return newThrowable(UnsupportedOperationException_class, message, asCause(cause))
}
func NewUnsupportedOperationException_Throwable(cause Throwing) *UnsupportedOperationException {
	c := asCause(cause)
	return newThrowable(UnsupportedOperationException_class, causeText(c), c)
}
func NewIndexOutOfBoundsException() *IndexOutOfBoundsException {
	return newThrowable(IndexOutOfBoundsException_class, NullString, nil)
}
func NewIndexOutOfBoundsException_String(message string) *IndexOutOfBoundsException {
	return newThrowable(IndexOutOfBoundsException_class, message, nil)
}
func NewIndexOutOfBoundsException_String_Throwable(message string, cause Throwing) *IndexOutOfBoundsException {
	return newThrowable(IndexOutOfBoundsException_class, message, asCause(cause))
}
func NewIndexOutOfBoundsException_Throwable(cause Throwing) *IndexOutOfBoundsException {
	c := asCause(cause)
	return newThrowable(IndexOutOfBoundsException_class, causeText(c), c)
}
func NewArrayIndexOutOfBoundsException() *ArrayIndexOutOfBoundsException {
	return newThrowable(ArrayIndexOutOfBoundsException_class, NullString, nil)
}
func NewArrayIndexOutOfBoundsException_String(message string) *ArrayIndexOutOfBoundsException {
	return newThrowable(ArrayIndexOutOfBoundsException_class, message, nil)
}
func NewArrayIndexOutOfBoundsException_String_Throwable(message string, cause Throwing) *ArrayIndexOutOfBoundsException {
	return newThrowable(ArrayIndexOutOfBoundsException_class, message, asCause(cause))
}
func NewArrayIndexOutOfBoundsException_Throwable(cause Throwing) *ArrayIndexOutOfBoundsException {
	c := asCause(cause)
	return newThrowable(ArrayIndexOutOfBoundsException_class, causeText(c), c)
}
func NewStringIndexOutOfBoundsException() *StringIndexOutOfBoundsException {
	return newThrowable(StringIndexOutOfBoundsException_class, NullString, nil)
}
func NewStringIndexOutOfBoundsException_String(message string) *StringIndexOutOfBoundsException {
	return newThrowable(StringIndexOutOfBoundsException_class, message, nil)
}
func NewStringIndexOutOfBoundsException_String_Throwable(message string, cause Throwing) *StringIndexOutOfBoundsException {
	return newThrowable(StringIndexOutOfBoundsException_class, message, asCause(cause))
}
func NewStringIndexOutOfBoundsException_Throwable(cause Throwing) *StringIndexOutOfBoundsException {
	c := asCause(cause)
	return newThrowable(StringIndexOutOfBoundsException_class, causeText(c), c)
}
func NewSecurityException() *SecurityException {
	return newThrowable(SecurityException_class, NullString, nil)
}
func NewSecurityException_String(message string) *SecurityException {
	return newThrowable(SecurityException_class, message, nil)
}
func NewSecurityException_String_Throwable(message string, cause Throwing) *SecurityException {
	return newThrowable(SecurityException_class, message, asCause(cause))
}
func NewSecurityException_Throwable(cause Throwing) *SecurityException {
	c := asCause(cause)
	return newThrowable(SecurityException_class, causeText(c), c)
}
func NewCloneNotSupportedException() *CloneNotSupportedException {
	return newThrowable(CloneNotSupportedException_class, NullString, nil)
}
func NewCloneNotSupportedException_String(message string) *CloneNotSupportedException {
	return newThrowable(CloneNotSupportedException_class, message, nil)
}
func NewCloneNotSupportedException_String_Throwable(message string, cause Throwing) *CloneNotSupportedException {
	return newThrowable(CloneNotSupportedException_class, message, asCause(cause))
}
func NewCloneNotSupportedException_Throwable(cause Throwing) *CloneNotSupportedException {
	c := asCause(cause)
	return newThrowable(CloneNotSupportedException_class, causeText(c), c)
}
func NewInterruptedException() *InterruptedException {
	return newThrowable(InterruptedException_class, NullString, nil)
}
func NewInterruptedException_String(message string) *InterruptedException {
	return newThrowable(InterruptedException_class, message, nil)
}
func NewInterruptedException_String_Throwable(message string, cause Throwing) *InterruptedException {
	return newThrowable(InterruptedException_class, message, asCause(cause))
}
func NewInterruptedException_Throwable(cause Throwing) *InterruptedException {
	c := asCause(cause)
	return newThrowable(InterruptedException_class, causeText(c), c)
}
func NewReflectiveOperationException() *ReflectiveOperationException {
	return newThrowable(ReflectiveOperationException_class, NullString, nil)
}
func NewReflectiveOperationException_String(message string) *ReflectiveOperationException {
	return newThrowable(ReflectiveOperationException_class, message, nil)
}
func NewReflectiveOperationException_String_Throwable(message string, cause Throwing) *ReflectiveOperationException {
	return newThrowable(ReflectiveOperationException_class, message, asCause(cause))
}
func NewReflectiveOperationException_Throwable(cause Throwing) *ReflectiveOperationException {
	c := asCause(cause)
	return newThrowable(ReflectiveOperationException_class, causeText(c), c)
}
func NewNoSuchFieldException() *NoSuchFieldException {
	return newThrowable(NoSuchFieldException_class, NullString, nil)
}
func NewNoSuchFieldException_String(message string) *NoSuchFieldException {
	return newThrowable(NoSuchFieldException_class, message, nil)
}
func NewNoSuchFieldException_String_Throwable(message string, cause Throwing) *NoSuchFieldException {
	return newThrowable(NoSuchFieldException_class, message, asCause(cause))
}
func NewNoSuchFieldException_Throwable(cause Throwing) *NoSuchFieldException {
	c := asCause(cause)
	return newThrowable(NoSuchFieldException_class, causeText(c), c)
}
func NewNoSuchMethodException() *NoSuchMethodException {
	return newThrowable(NoSuchMethodException_class, NullString, nil)
}
func NewNoSuchMethodException_String(message string) *NoSuchMethodException {
	return newThrowable(NoSuchMethodException_class, message, nil)
}
func NewNoSuchMethodException_String_Throwable(message string, cause Throwing) *NoSuchMethodException {
	return newThrowable(NoSuchMethodException_class, message, asCause(cause))
}
func NewNoSuchMethodException_Throwable(cause Throwing) *NoSuchMethodException {
	c := asCause(cause)
	return newThrowable(NoSuchMethodException_class, causeText(c), c)
}
func NewIllegalAccessException() *IllegalAccessException {
	return newThrowable(IllegalAccessException_class, NullString, nil)
}
func NewIllegalAccessException_String(message string) *IllegalAccessException {
	return newThrowable(IllegalAccessException_class, message, nil)
}
func NewIllegalAccessException_String_Throwable(message string, cause Throwing) *IllegalAccessException {
	return newThrowable(IllegalAccessException_class, message, asCause(cause))
}
func NewIllegalAccessException_Throwable(cause Throwing) *IllegalAccessException {
	c := asCause(cause)
	return newThrowable(IllegalAccessException_class, causeText(c), c)
}
func NewClassNotFoundException() *ClassNotFoundException {
	return newThrowable(ClassNotFoundException_class, NullString, nil)
}
func NewClassNotFoundException_String(message string) *ClassNotFoundException {
	return newThrowable(ClassNotFoundException_class, message, nil)
}
func NewClassNotFoundException_String_Throwable(message string, cause Throwing) *ClassNotFoundException {
	return newThrowable(ClassNotFoundException_class, message, asCause(cause))
}
func NewClassNotFoundException_Throwable(cause Throwing) *ClassNotFoundException {
	c := asCause(cause)
	return newThrowable(ClassNotFoundException_class, causeText(c), c)
}
func NewNoSuchElementException() *NoSuchElementException {
	return newThrowable(NoSuchElementException_class, NullString, nil)
}
func NewNoSuchElementException_String(message string) *NoSuchElementException {
	return newThrowable(NoSuchElementException_class, message, nil)
}
func NewNoSuchElementException_String_Throwable(message string, cause Throwing) *NoSuchElementException {
	return newThrowable(NoSuchElementException_class, message, asCause(cause))
}
func NewNoSuchElementException_Throwable(cause Throwing) *NoSuchElementException {
	c := asCause(cause)
	return newThrowable(NoSuchElementException_class, causeText(c), c)
}
func NewInputMismatchException() *InputMismatchException {
	return newThrowable(InputMismatchException_class, NullString, nil)
}
func NewInputMismatchException_String(message string) *InputMismatchException {
	return newThrowable(InputMismatchException_class, message, nil)
}
func NewInputMismatchException_String_Throwable(message string, cause Throwing) *InputMismatchException {
	return newThrowable(InputMismatchException_class, message, asCause(cause))
}
func NewInputMismatchException_Throwable(cause Throwing) *InputMismatchException {
	c := asCause(cause)
	return newThrowable(InputMismatchException_class, causeText(c), c)
}
func NewConcurrentModificationException() *ConcurrentModificationException {
	return newThrowable(ConcurrentModificationException_class, NullString, nil)
}
func NewConcurrentModificationException_String(message string) *ConcurrentModificationException {
	return newThrowable(ConcurrentModificationException_class, message, nil)
}
func NewConcurrentModificationException_String_Throwable(message string, cause Throwing) *ConcurrentModificationException {
	return newThrowable(ConcurrentModificationException_class, message, asCause(cause))
}
func NewConcurrentModificationException_Throwable(cause Throwing) *ConcurrentModificationException {
	c := asCause(cause)
	return newThrowable(ConcurrentModificationException_class, causeText(c), c)
}
func NewEmptyStackException() *EmptyStackException {
	return newThrowable(EmptyStackException_class, NullString, nil)
}
func NewEmptyStackException_String(message string) *EmptyStackException {
	return newThrowable(EmptyStackException_class, message, nil)
}
func NewEmptyStackException_String_Throwable(message string, cause Throwing) *EmptyStackException {
	return newThrowable(EmptyStackException_class, message, asCause(cause))
}
func NewEmptyStackException_Throwable(cause Throwing) *EmptyStackException {
	c := asCause(cause)
	return newThrowable(EmptyStackException_class, causeText(c), c)
}
func NewIllegalFormatException() *IllegalFormatException {
	return newThrowable(IllegalFormatException_class, NullString, nil)
}
func NewIllegalFormatException_String(message string) *IllegalFormatException {
	return newThrowable(IllegalFormatException_class, message, nil)
}
func NewIllegalFormatException_String_Throwable(message string, cause Throwing) *IllegalFormatException {
	return newThrowable(IllegalFormatException_class, message, asCause(cause))
}
func NewIllegalFormatException_Throwable(cause Throwing) *IllegalFormatException {
	c := asCause(cause)
	return newThrowable(IllegalFormatException_class, causeText(c), c)
}
func NewUnknownFormatConversionException() *UnknownFormatConversionException {
	return newThrowable(UnknownFormatConversionException_class, NullString, nil)
}
func NewUnknownFormatConversionException_String(message string) *UnknownFormatConversionException {
	return newThrowable(UnknownFormatConversionException_class, message, nil)
}
func NewUnknownFormatConversionException_String_Throwable(message string, cause Throwing) *UnknownFormatConversionException {
	return newThrowable(UnknownFormatConversionException_class, message, asCause(cause))
}
func NewUnknownFormatConversionException_Throwable(cause Throwing) *UnknownFormatConversionException {
	c := asCause(cause)
	return newThrowable(UnknownFormatConversionException_class, causeText(c), c)
}
func NewIllegalFormatConversionException() *IllegalFormatConversionException {
	return newThrowable(IllegalFormatConversionException_class, NullString, nil)
}
func NewIllegalFormatConversionException_String(message string) *IllegalFormatConversionException {
	return newThrowable(IllegalFormatConversionException_class, message, nil)
}
func NewIllegalFormatConversionException_String_Throwable(message string, cause Throwing) *IllegalFormatConversionException {
	return newThrowable(IllegalFormatConversionException_class, message, asCause(cause))
}
func NewIllegalFormatConversionException_Throwable(cause Throwing) *IllegalFormatConversionException {
	c := asCause(cause)
	return newThrowable(IllegalFormatConversionException_class, causeText(c), c)
}
func NewMissingFormatArgumentException() *MissingFormatArgumentException {
	return newThrowable(MissingFormatArgumentException_class, NullString, nil)
}
func NewMissingFormatArgumentException_String(message string) *MissingFormatArgumentException {
	return newThrowable(MissingFormatArgumentException_class, message, nil)
}
func NewMissingFormatArgumentException_String_Throwable(message string, cause Throwing) *MissingFormatArgumentException {
	return newThrowable(MissingFormatArgumentException_class, message, asCause(cause))
}
func NewMissingFormatArgumentException_Throwable(cause Throwing) *MissingFormatArgumentException {
	c := asCause(cause)
	return newThrowable(MissingFormatArgumentException_class, causeText(c), c)
}
func NewMissingFormatWidthException() *MissingFormatWidthException {
	return newThrowable(MissingFormatWidthException_class, NullString, nil)
}
func NewMissingFormatWidthException_String(message string) *MissingFormatWidthException {
	return newThrowable(MissingFormatWidthException_class, message, nil)
}
func NewMissingFormatWidthException_String_Throwable(message string, cause Throwing) *MissingFormatWidthException {
	return newThrowable(MissingFormatWidthException_class, message, asCause(cause))
}
func NewMissingFormatWidthException_Throwable(cause Throwing) *MissingFormatWidthException {
	c := asCause(cause)
	return newThrowable(MissingFormatWidthException_class, causeText(c), c)
}
func NewDuplicateFormatFlagsException() *DuplicateFormatFlagsException {
	return newThrowable(DuplicateFormatFlagsException_class, NullString, nil)
}
func NewDuplicateFormatFlagsException_String(message string) *DuplicateFormatFlagsException {
	return newThrowable(DuplicateFormatFlagsException_class, message, nil)
}
func NewDuplicateFormatFlagsException_String_Throwable(message string, cause Throwing) *DuplicateFormatFlagsException {
	return newThrowable(DuplicateFormatFlagsException_class, message, asCause(cause))
}
func NewDuplicateFormatFlagsException_Throwable(cause Throwing) *DuplicateFormatFlagsException {
	c := asCause(cause)
	return newThrowable(DuplicateFormatFlagsException_class, causeText(c), c)
}
func NewFormatFlagsConversionMismatchException() *FormatFlagsConversionMismatchException {
	return newThrowable(FormatFlagsConversionMismatchException_class, NullString, nil)
}
func NewFormatFlagsConversionMismatchException_String(message string) *FormatFlagsConversionMismatchException {
	return newThrowable(FormatFlagsConversionMismatchException_class, message, nil)
}
func NewFormatFlagsConversionMismatchException_String_Throwable(message string, cause Throwing) *FormatFlagsConversionMismatchException {
	return newThrowable(FormatFlagsConversionMismatchException_class, message, asCause(cause))
}
func NewFormatFlagsConversionMismatchException_Throwable(cause Throwing) *FormatFlagsConversionMismatchException {
	c := asCause(cause)
	return newThrowable(FormatFlagsConversionMismatchException_class, causeText(c), c)
}
func NewIllegalFormatFlagsException() *IllegalFormatFlagsException {
	return newThrowable(IllegalFormatFlagsException_class, NullString, nil)
}
func NewIllegalFormatFlagsException_String(message string) *IllegalFormatFlagsException {
	return newThrowable(IllegalFormatFlagsException_class, message, nil)
}
func NewIllegalFormatFlagsException_String_Throwable(message string, cause Throwing) *IllegalFormatFlagsException {
	return newThrowable(IllegalFormatFlagsException_class, message, asCause(cause))
}
func NewIllegalFormatFlagsException_Throwable(cause Throwing) *IllegalFormatFlagsException {
	c := asCause(cause)
	return newThrowable(IllegalFormatFlagsException_class, causeText(c), c)
}
func NewIllegalFormatPrecisionException() *IllegalFormatPrecisionException {
	return newThrowable(IllegalFormatPrecisionException_class, NullString, nil)
}
func NewIllegalFormatPrecisionException_String(message string) *IllegalFormatPrecisionException {
	return newThrowable(IllegalFormatPrecisionException_class, message, nil)
}
func NewIllegalFormatPrecisionException_String_Throwable(message string, cause Throwing) *IllegalFormatPrecisionException {
	return newThrowable(IllegalFormatPrecisionException_class, message, asCause(cause))
}
func NewIllegalFormatPrecisionException_Throwable(cause Throwing) *IllegalFormatPrecisionException {
	c := asCause(cause)
	return newThrowable(IllegalFormatPrecisionException_class, causeText(c), c)
}
func NewIllegalFormatWidthException() *IllegalFormatWidthException {
	return newThrowable(IllegalFormatWidthException_class, NullString, nil)
}
func NewIllegalFormatWidthException_String(message string) *IllegalFormatWidthException {
	return newThrowable(IllegalFormatWidthException_class, message, nil)
}
func NewIllegalFormatWidthException_String_Throwable(message string, cause Throwing) *IllegalFormatWidthException {
	return newThrowable(IllegalFormatWidthException_class, message, asCause(cause))
}
func NewIllegalFormatWidthException_Throwable(cause Throwing) *IllegalFormatWidthException {
	c := asCause(cause)
	return newThrowable(IllegalFormatWidthException_class, causeText(c), c)
}
func NewPatternSyntaxException() *PatternSyntaxException {
	return newThrowable(PatternSyntaxException_class, NullString, nil)
}
func NewPatternSyntaxException_String(message string) *PatternSyntaxException {
	return newThrowable(PatternSyntaxException_class, message, nil)
}
func NewPatternSyntaxException_String_Throwable(message string, cause Throwing) *PatternSyntaxException {
	return newThrowable(PatternSyntaxException_class, message, asCause(cause))
}
func NewPatternSyntaxException_Throwable(cause Throwing) *PatternSyntaxException {
	c := asCause(cause)
	return newThrowable(PatternSyntaxException_class, causeText(c), c)
}
func NewIOException(message string) *IOException {
	return newThrowable(IOException_class, message, nil)
}
func NewIOException_String(message string) *IOException {
	return newThrowable(IOException_class, message, nil)
}
func NewIOException_String_Throwable(message string, cause Throwing) *IOException {
	return newThrowable(IOException_class, message, asCause(cause))
}
func NewIOException_Throwable(cause Throwing) *IOException {
	c := asCause(cause)
	return newThrowable(IOException_class, causeText(c), c)
}
func NewUncheckedIOException() *UncheckedIOException {
	return newThrowable(UncheckedIOException_class, NullString, nil)
}
func NewUncheckedIOException_String(message string) *UncheckedIOException {
	return newThrowable(UncheckedIOException_class, message, nil)
}
func NewUncheckedIOException_String_Throwable(message string, cause Throwing) *UncheckedIOException {
	return newThrowable(UncheckedIOException_class, message, asCause(cause))
}
func NewUncheckedIOException_Throwable(cause Throwing) *UncheckedIOException {
	c := asCause(cause)
	return newThrowable(UncheckedIOException_class, causeText(c), c)
}
func NewFileNotFoundException() *FileNotFoundException {
	return newThrowable(FileNotFoundException_class, NullString, nil)
}
func NewFileNotFoundException_String(message string) *FileNotFoundException {
	return newThrowable(FileNotFoundException_class, message, nil)
}
func NewFileNotFoundException_String_Throwable(message string, cause Throwing) *FileNotFoundException {
	return newThrowable(FileNotFoundException_class, message, asCause(cause))
}
func NewFileNotFoundException_Throwable(cause Throwing) *FileNotFoundException {
	c := asCause(cause)
	return newThrowable(FileNotFoundException_class, causeText(c), c)
}
func NewEOFException() *EOFException { return newThrowable(EOFException_class, NullString, nil) }
func NewEOFException_String(message string) *EOFException {
	return newThrowable(EOFException_class, message, nil)
}
func NewEOFException_String_Throwable(message string, cause Throwing) *EOFException {
	return newThrowable(EOFException_class, message, asCause(cause))
}
func NewEOFException_Throwable(cause Throwing) *EOFException {
	c := asCause(cause)
	return newThrowable(EOFException_class, causeText(c), c)
}
func NewUnsupportedEncodingException() *UnsupportedEncodingException {
	return newThrowable(UnsupportedEncodingException_class, NullString, nil)
}
func NewUnsupportedEncodingException_String(message string) *UnsupportedEncodingException {
	return newThrowable(UnsupportedEncodingException_class, message, nil)
}
func NewUnsupportedEncodingException_String_Throwable(message string, cause Throwing) *UnsupportedEncodingException {
	return newThrowable(UnsupportedEncodingException_class, message, asCause(cause))
}
func NewUnsupportedEncodingException_Throwable(cause Throwing) *UnsupportedEncodingException {
	c := asCause(cause)
	return newThrowable(UnsupportedEncodingException_class, causeText(c), c)
}
func NewCharacterCodingException() *CharacterCodingException {
	return newThrowable(CharacterCodingException_class, NullString, nil)
}
func NewCharacterCodingException_String(message string) *CharacterCodingException {
	return newThrowable(CharacterCodingException_class, message, nil)
}
func NewCharacterCodingException_String_Throwable(message string, cause Throwing) *CharacterCodingException {
	return newThrowable(CharacterCodingException_class, message, asCause(cause))
}
func NewCharacterCodingException_Throwable(cause Throwing) *CharacterCodingException {
	c := asCause(cause)
	return newThrowable(CharacterCodingException_class, causeText(c), c)
}
func NewMalformedInputException() *MalformedInputException {
	return newThrowable(MalformedInputException_class, NullString, nil)
}
func NewMalformedInputException_String(message string) *MalformedInputException {
	return newThrowable(MalformedInputException_class, message, nil)
}
func NewMalformedInputException_String_Throwable(message string, cause Throwing) *MalformedInputException {
	return newThrowable(MalformedInputException_class, message, asCause(cause))
}
func NewMalformedInputException_Throwable(cause Throwing) *MalformedInputException {
	c := asCause(cause)
	return newThrowable(MalformedInputException_class, causeText(c), c)
}
func NewIllegalCharsetNameException() *IllegalCharsetNameException {
	return newThrowable(IllegalCharsetNameException_class, NullString, nil)
}
func NewIllegalCharsetNameException_String(message string) *IllegalCharsetNameException {
	return newThrowable(IllegalCharsetNameException_class, message, nil)
}
func NewIllegalCharsetNameException_String_Throwable(message string, cause Throwing) *IllegalCharsetNameException {
	return newThrowable(IllegalCharsetNameException_class, message, asCause(cause))
}
func NewIllegalCharsetNameException_Throwable(cause Throwing) *IllegalCharsetNameException {
	c := asCause(cause)
	return newThrowable(IllegalCharsetNameException_class, causeText(c), c)
}
func NewUnsupportedCharsetException() *UnsupportedCharsetException {
	return newThrowable(UnsupportedCharsetException_class, NullString, nil)
}
func NewUnsupportedCharsetException_String(message string) *UnsupportedCharsetException {
	return newThrowable(UnsupportedCharsetException_class, message, nil)
}
func NewUnsupportedCharsetException_String_Throwable(message string, cause Throwing) *UnsupportedCharsetException {
	return newThrowable(UnsupportedCharsetException_class, message, asCause(cause))
}
func NewUnsupportedCharsetException_Throwable(cause Throwing) *UnsupportedCharsetException {
	c := asCause(cause)
	return newThrowable(UnsupportedCharsetException_class, causeText(c), c)
}
func NewFileSystemException() *FileSystemException {
	return newThrowable(FileSystemException_class, NullString, nil)
}
func NewFileSystemException_String(message string) *FileSystemException {
	return newThrowable(FileSystemException_class, message, nil)
}
func NewFileSystemException_String_Throwable(message string, cause Throwing) *FileSystemException {
	return newThrowable(FileSystemException_class, message, asCause(cause))
}
func NewFileSystemException_Throwable(cause Throwing) *FileSystemException {
	c := asCause(cause)
	return newThrowable(FileSystemException_class, causeText(c), c)
}
func NewNoSuchFileException() *NoSuchFileException {
	return newThrowable(NoSuchFileException_class, NullString, nil)
}
func NewNoSuchFileException_String(message string) *NoSuchFileException {
	return newThrowable(NoSuchFileException_class, message, nil)
}
func NewNoSuchFileException_String_Throwable(message string, cause Throwing) *NoSuchFileException {
	return newThrowable(NoSuchFileException_class, message, asCause(cause))
}
func NewNoSuchFileException_Throwable(cause Throwing) *NoSuchFileException {
	c := asCause(cause)
	return newThrowable(NoSuchFileException_class, causeText(c), c)
}
func NewFileAlreadyExistsException() *FileAlreadyExistsException {
	return newThrowable(FileAlreadyExistsException_class, NullString, nil)
}
func NewFileAlreadyExistsException_String(message string) *FileAlreadyExistsException {
	return newThrowable(FileAlreadyExistsException_class, message, nil)
}
func NewFileAlreadyExistsException_String_Throwable(message string, cause Throwing) *FileAlreadyExistsException {
	return newThrowable(FileAlreadyExistsException_class, message, asCause(cause))
}
func NewFileAlreadyExistsException_Throwable(cause Throwing) *FileAlreadyExistsException {
	c := asCause(cause)
	return newThrowable(FileAlreadyExistsException_class, causeText(c), c)
}
func NewDirectoryNotEmptyException() *DirectoryNotEmptyException {
	return newThrowable(DirectoryNotEmptyException_class, NullString, nil)
}
func NewDirectoryNotEmptyException_String(message string) *DirectoryNotEmptyException {
	return newThrowable(DirectoryNotEmptyException_class, message, nil)
}
func NewDirectoryNotEmptyException_String_Throwable(message string, cause Throwing) *DirectoryNotEmptyException {
	return newThrowable(DirectoryNotEmptyException_class, message, asCause(cause))
}
func NewDirectoryNotEmptyException_Throwable(cause Throwing) *DirectoryNotEmptyException {
	c := asCause(cause)
	return newThrowable(DirectoryNotEmptyException_class, causeText(c), c)
}
func NewNotDirectoryException() *NotDirectoryException {
	return newThrowable(NotDirectoryException_class, NullString, nil)
}
func NewNotDirectoryException_String(message string) *NotDirectoryException {
	return newThrowable(NotDirectoryException_class, message, nil)
}
func NewNotDirectoryException_String_Throwable(message string, cause Throwing) *NotDirectoryException {
	return newThrowable(NotDirectoryException_class, message, asCause(cause))
}
func NewNotDirectoryException_Throwable(cause Throwing) *NotDirectoryException {
	c := asCause(cause)
	return newThrowable(NotDirectoryException_class, causeText(c), c)
}
func NewAccessDeniedException() *AccessDeniedException {
	return newThrowable(AccessDeniedException_class, NullString, nil)
}
func NewAccessDeniedException_String(message string) *AccessDeniedException {
	return newThrowable(AccessDeniedException_class, message, nil)
}
func NewAccessDeniedException_String_Throwable(message string, cause Throwing) *AccessDeniedException {
	return newThrowable(AccessDeniedException_class, message, asCause(cause))
}
func NewAccessDeniedException_Throwable(cause Throwing) *AccessDeniedException {
	c := asCause(cause)
	return newThrowable(AccessDeniedException_class, causeText(c), c)
}
func NewInvalidPathException() *InvalidPathException {
	return newThrowable(InvalidPathException_class, NullString, nil)
}
func NewInvalidPathException_String(message string) *InvalidPathException {
	return newThrowable(InvalidPathException_class, message, nil)
}
func NewInvalidPathException_String_Throwable(message string, cause Throwing) *InvalidPathException {
	return newThrowable(InvalidPathException_class, message, asCause(cause))
}
func NewInvalidPathException_Throwable(cause Throwing) *InvalidPathException {
	c := asCause(cause)
	return newThrowable(InvalidPathException_class, causeText(c), c)
}
func NewZipException() *ZipException { return newThrowable(ZipException_class, NullString, nil) }
func NewZipException_String(message string) *ZipException {
	return newThrowable(ZipException_class, message, nil)
}
func NewZipException_String_Throwable(message string, cause Throwing) *ZipException {
	return newThrowable(ZipException_class, message, asCause(cause))
}
func NewZipException_Throwable(cause Throwing) *ZipException {
	c := asCause(cause)
	return newThrowable(ZipException_class, causeText(c), c)
}
func NewSQLException() *SQLException { return newThrowable(SQLException_class, NullString, nil) }
func NewSQLException_String(message string) *SQLException {
	return newThrowable(SQLException_class, message, nil)
}
func NewSQLException_String_Throwable(message string, cause Throwing) *SQLException {
	return newThrowable(SQLException_class, message, asCause(cause))
}
func NewSQLException_Throwable(cause Throwing) *SQLException {
	c := asCause(cause)
	return newThrowable(SQLException_class, causeText(c), c)
}
func NewBatchUpdateException() *BatchUpdateException {
	return newThrowable(BatchUpdateException_class, NullString, nil)
}
func NewBatchUpdateException_String(message string) *BatchUpdateException {
	return newThrowable(BatchUpdateException_class, message, nil)
}
func NewBatchUpdateException_String_Throwable(message string, cause Throwing) *BatchUpdateException {
	return newThrowable(BatchUpdateException_class, message, asCause(cause))
}
func NewBatchUpdateException_Throwable(cause Throwing) *BatchUpdateException {
	c := asCause(cause)
	return newThrowable(BatchUpdateException_class, causeText(c), c)
}
func NewSQLiteException() *SQLiteException {
	return newThrowable(SQLiteException_class, NullString, nil)
}
func NewSQLiteException_String(message string) *SQLiteException {
	return newThrowable(SQLiteException_class, message, nil)
}
func NewSQLiteException_String_Throwable(message string, cause Throwing) *SQLiteException {
	return newThrowable(SQLiteException_class, message, asCause(cause))
}
func NewSQLiteException_Throwable(cause Throwing) *SQLiteException {
	c := asCause(cause)
	return newThrowable(SQLiteException_class, causeText(c), c)
}
func NewBufferUnderflowException() *BufferUnderflowException {
	return newThrowable(BufferUnderflowException_class, NullString, nil)
}
func NewBufferUnderflowException_String(message string) *BufferUnderflowException {
	return newThrowable(BufferUnderflowException_class, message, nil)
}
func NewBufferUnderflowException_String_Throwable(message string, cause Throwing) *BufferUnderflowException {
	return newThrowable(BufferUnderflowException_class, message, asCause(cause))
}
func NewBufferUnderflowException_Throwable(cause Throwing) *BufferUnderflowException {
	c := asCause(cause)
	return newThrowable(BufferUnderflowException_class, causeText(c), c)
}
func NewBufferOverflowException() *BufferOverflowException {
	return newThrowable(BufferOverflowException_class, NullString, nil)
}
func NewBufferOverflowException_String(message string) *BufferOverflowException {
	return newThrowable(BufferOverflowException_class, message, nil)
}
func NewBufferOverflowException_String_Throwable(message string, cause Throwing) *BufferOverflowException {
	return newThrowable(BufferOverflowException_class, message, asCause(cause))
}
func NewBufferOverflowException_Throwable(cause Throwing) *BufferOverflowException {
	c := asCause(cause)
	return newThrowable(BufferOverflowException_class, causeText(c), c)
}
func NewGeneralSecurityException() *GeneralSecurityException {
	return newThrowable(GeneralSecurityException_class, NullString, nil)
}
func NewGeneralSecurityException_String(message string) *GeneralSecurityException {
	return newThrowable(GeneralSecurityException_class, message, nil)
}
func NewGeneralSecurityException_String_Throwable(message string, cause Throwing) *GeneralSecurityException {
	return newThrowable(GeneralSecurityException_class, message, asCause(cause))
}
func NewGeneralSecurityException_Throwable(cause Throwing) *GeneralSecurityException {
	c := asCause(cause)
	return newThrowable(GeneralSecurityException_class, causeText(c), c)
}
func NewNoSuchAlgorithmException() *NoSuchAlgorithmException {
	return newThrowable(NoSuchAlgorithmException_class, NullString, nil)
}
func NewNoSuchAlgorithmException_String(message string) *NoSuchAlgorithmException {
	return newThrowable(NoSuchAlgorithmException_class, message, nil)
}
func NewNoSuchAlgorithmException_String_Throwable(message string, cause Throwing) *NoSuchAlgorithmException {
	return newThrowable(NoSuchAlgorithmException_class, message, asCause(cause))
}
func NewNoSuchAlgorithmException_Throwable(cause Throwing) *NoSuchAlgorithmException {
	c := asCause(cause)
	return newThrowable(NoSuchAlgorithmException_class, causeText(c), c)
}
func NewExecutionException() *ExecutionException {
	return newThrowable(ExecutionException_class, NullString, nil)
}
func NewExecutionException_String(message string) *ExecutionException {
	return newThrowable(ExecutionException_class, message, nil)
}
func NewExecutionException_String_Throwable(message string, cause Throwing) *ExecutionException {
	return newThrowable(ExecutionException_class, message, asCause(cause))
}
func NewExecutionException_Throwable(cause Throwing) *ExecutionException {
	c := asCause(cause)
	return newThrowable(ExecutionException_class, causeText(c), c)
}
func NewTimeoutException() *TimeoutException {
	return newThrowable(TimeoutException_class, NullString, nil)
}
func NewTimeoutException_String(message string) *TimeoutException {
	return newThrowable(TimeoutException_class, message, nil)
}
func NewTimeoutException_String_Throwable(message string, cause Throwing) *TimeoutException {
	return newThrowable(TimeoutException_class, message, asCause(cause))
}
func NewTimeoutException_Throwable(cause Throwing) *TimeoutException {
	c := asCause(cause)
	return newThrowable(TimeoutException_class, causeText(c), c)
}
func NewComparisonFailure() *ComparisonFailure {
	return newThrowable(ComparisonFailure_class, NullString, nil)
}
func NewComparisonFailure_String(message string) *ComparisonFailure {
	return newThrowable(ComparisonFailure_class, message, nil)
}
func NewComparisonFailure_String_Throwable(message string, cause Throwing) *ComparisonFailure {
	return newThrowable(ComparisonFailure_class, message, asCause(cause))
}
func NewComparisonFailure_Throwable(cause Throwing) *ComparisonFailure {
	c := asCause(cause)
	return newThrowable(ComparisonFailure_class, causeText(c), c)
}
func NewAssumptionViolatedException() *AssumptionViolatedException {
	return newThrowable(AssumptionViolatedException_class, NullString, nil)
}
func NewAssumptionViolatedException_String(message string) *AssumptionViolatedException {
	return newThrowable(AssumptionViolatedException_class, message, nil)
}
func NewAssumptionViolatedException_String_Throwable(message string, cause Throwing) *AssumptionViolatedException {
	return newThrowable(AssumptionViolatedException_class, message, asCause(cause))
}
func NewAssumptionViolatedException_Throwable(cause Throwing) *AssumptionViolatedException {
	c := asCause(cause)
	return newThrowable(AssumptionViolatedException_class, causeText(c), c)
}
func NewArrayComparisonFailure() *ArrayComparisonFailure {
	return newThrowable(ArrayComparisonFailure_class, NullString, nil)
}
func NewArrayComparisonFailure_String(message string) *ArrayComparisonFailure {
	return newThrowable(ArrayComparisonFailure_class, message, nil)
}
func NewArrayComparisonFailure_String_Throwable(message string, cause Throwing) *ArrayComparisonFailure {
	return newThrowable(ArrayComparisonFailure_class, message, asCause(cause))
}
func NewArrayComparisonFailure_Throwable(cause Throwing) *ArrayComparisonFailure {
	c := asCause(cause)
	return newThrowable(ArrayComparisonFailure_class, causeText(c), c)
}

func asCause(c Throwing) *Throwable {
	if c == nil {
		return nil
	}
	return c.AsThrowable()
}
